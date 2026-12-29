package regex

import (
	"fmt"
	"strconv"
	"strings"
)

// opcode says what kind of NFA state a State is.
type opcode int

const (
	// opRune consumes one input rune equal to State.R, then moves to Out.
	opRune opcode = iota
	// opAny consumes any one input rune except '\n', then moves to Out.
	opAny
	// opNop consumes nothing and moves to Out (an "epsilon" transition).
	opNop
	// opMatch means the whole pattern has matched.
	opMatch
)

// State is one state of a Thompson NFA.
//
// In Thompson's construction every state has at most two outgoing arrows, so
// two pointer fields are enough. Out1 is unused until alternation (M2).
type State struct {
	Op   opcode
	R    rune
	Out  *State
	Out1 *State
	id   int // index in prog.states; lets the matcher track states in a slice
}

// prog is a compiled NFA: the start state plus every state, indexed by id.
type prog struct {
	start  *State
	states []*State
}

// frag is a partly built NFA: a start state plus a list of "dangling" arrows
// that don't point anywhere yet. Each entry is the address of an Out or Out1
// field, so it can be filled in (patched) once we know what comes next.
//
// This is the core trick of Thompson's construction: each AST node compiles to
// a fragment, and fragments are glued together by patching one fragment's
// dangling arrows to point at the next fragment's start.
type frag struct {
	start *State
	out   []**State
}

// patch points every dangling arrow in out at s.
func patch(out []**State, s *State) {
	for _, p := range out {
		*p = s
	}
}

type compiler struct {
	prog *prog
}

func (c *compiler) newState(op opcode) *State {
	s := &State{Op: op, id: len(c.prog.states)}
	c.prog.states = append(c.prog.states, s)
	return s
}

// compile turns an AST into an NFA.
func compile(n Node) *prog {
	c := &compiler{prog: &prog{}}
	f := c.compile(n)
	patch(f.out, c.newState(opMatch))
	c.prog.start = f.start
	return c.prog
}

func (c *compiler) compile(n Node) frag {
	switch n := n.(type) {
	case Empty:
		// A state that consumes nothing, with one dangling arrow.
		s := c.newState(opNop)
		return frag{start: s, out: []**State{&s.Out}}

	case Literal:
		//  start --R--> (dangling)
		s := c.newState(opRune)
		s.R = n.R
		return frag{start: s, out: []**State{&s.Out}}

	case Any:
		//  start --any rune but '\n'--> (dangling)
		s := c.newState(opAny)
		return frag{start: s, out: []**State{&s.Out}}

	case Concat:
		// Compile each part, and point each part's dangling arrows at the
		// start of the next part. The last part's arrows stay dangling.
		f := c.compile(n.Subs[0])
		for _, sub := range n.Subs[1:] {
			next := c.compile(sub)
			patch(f.out, next.start)
			f.out = next.out
		}
		return f

	default:
		panic(fmt.Sprintf("regex: compile: unknown node type %T", n))
	}
}

// dump returns a readable listing of the NFA, one state per line, such as
//
//	start 0
//	0 rune 'a' -> 1
//	1 match
//
// It exists for tests and for debugging.
func (p *prog) dump() string {
	var b strings.Builder
	fmt.Fprintf(&b, "start %d\n", p.start.id)
	for _, s := range p.states {
		switch s.Op {
		case opRune:
			fmt.Fprintf(&b, "%d rune %s -> %d\n", s.id, strconv.QuoteRune(s.R), s.Out.id)
		case opAny:
			fmt.Fprintf(&b, "%d any -> %d\n", s.id, s.Out.id)
		case opNop:
			fmt.Fprintf(&b, "%d nop -> %d\n", s.id, s.Out.id)
		case opMatch:
			fmt.Fprintf(&b, "%d match\n", s.id)
		}
	}
	return b.String()
}
