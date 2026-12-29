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
	// opClass consumes one input rune in State.Class, then moves to Out.
	opClass
	// opNop consumes nothing and moves to Out (an "epsilon" transition).
	opNop
	// opBegin consumes nothing and moves to Out, but only at the start of
	// the input (^). It is a zero-width assertion: a condition on the
	// position, not on a rune.
	opBegin
	// opEnd consumes nothing and moves to Out, but only at the end of the
	// input ($).
	opEnd
	// opSplit consumes nothing and moves to both Out and Out1 at once.
	// Out is the preferred branch, which will matter for match positions.
	opSplit
	// opMatch means the whole pattern has matched.
	opMatch
)

// State is one state of a Thompson NFA.
//
// In Thompson's construction every state has at most two outgoing arrows, so
// two pointer fields are enough. Only opSplit uses Out1.
type State struct {
	Op    opcode
	R     rune      // for opRune
	Class charClass // for opClass
	Out   *State
	Out1  *State
	id    int // index in prog.states; lets the matcher track states in a slice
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

	// nullable reports whether the fragment can match the empty string,
	// such as a*, (a|) or ^. Star needs to know this; see star.
	nullable bool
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
		return frag{start: s, out: []**State{&s.Out}, nullable: true}

	case Literal:
		//  start --R--> (dangling)
		s := c.newState(opRune)
		s.R = n.R
		return frag{start: s, out: []**State{&s.Out}}

	case Any:
		//  start --any rune but '\n'--> (dangling)
		s := c.newState(opAny)
		return frag{start: s, out: []**State{&s.Out}}

	case Class:
		//  start --any rune in the class--> (dangling)
		s := c.newState(opClass)
		s.Class = n.Ranges
		return frag{start: s, out: []**State{&s.Out}}

	case Begin:
		s := c.newState(opBegin)
		return frag{start: s, out: []**State{&s.Out}, nullable: true}

	case End:
		s := c.newState(opEnd)
		return frag{start: s, out: []**State{&s.Out}, nullable: true}

	case Concat:
		// Compile each part, and point each part's dangling arrows at the
		// start of the next part. The last part's arrows stay dangling.
		f := c.compile(n.Subs[0])
		for _, sub := range n.Subs[1:] {
			next := c.compile(sub)
			patch(f.out, next.start)
			f.out = next.out
			f.nullable = f.nullable && next.nullable
		}
		return f

	case Alternate:
		// a|b|c becomes a chain of two-way splits, built from the right:
		//
		//	split --> a --> (dangling)
		//	  \
		//	   split --> b --> (dangling)
		//	     \
		//	      c --> (dangling)
		//
		// Each alternative's dangling arrows stay dangling, so whatever comes
		// after the alternation follows all of them.
		subs := make([]frag, len(n.Subs))
		for i, sub := range n.Subs {
			subs[i] = c.compile(sub)
		}
		f := subs[len(subs)-1]
		for i := len(subs) - 2; i >= 0; i-- {
			s := c.newState(opSplit)
			s.Out = subs[i].start // earlier alternative is preferred
			s.Out1 = f.start
			f = frag{start: s, out: join(subs[i].out, f.out), nullable: subs[i].nullable || f.nullable}
		}
		return f

	case Star:
		return c.star(c.compile(n.Sub))

	case Plus:
		return c.plus(c.compile(n.Sub))

	case Quest:
		return c.quest(c.compile(n.Sub))

	case Repeat:
		// No new NFA shapes: expand x{2,4} into xx(x(x)?)? and compile that.
		// Each copy is compiled separately, so it gets its own states.
		return c.compile(n.expand())

	default:
		panic(fmt.Sprintf("regex: compile: unknown node type %T", n))
	}
}

// star builds e*: a split that either enters e or leaves. e loops back to the
// split, so it can run any number of times.
//
//	      +-----------+
//	      v           |
//	--> split --> e --+
//	      \
//	       +--> (dangling)
//
// If e can match the empty string, this shape breaks the priority order. Take
// (|a)* on "a": the split prefers entering e, e prefers its empty branch, and
// that leads straight back to the split, which add has already visited in this
// step, so the most preferred path is dropped instead of leaving the loop
// with an empty match. The 'a' thread is then first in line, and wins, giving
// "a" where Perl and Go give "".
//
// The fix (the same as Go's, golang.org/issue/46123) is to build (e+)?
// instead, which matches the same strings: its outer split can leave without
// re-entering a state that was already visited.
func (c *compiler) star(e frag) frag {
	if e.nullable {
		return c.quest(c.plus(e))
	}
	s := c.newState(opSplit)
	s.Out = e.start // prefer another round of e (greedy)
	patch(e.out, s)
	return frag{start: s, out: []**State{&s.Out1}, nullable: true}
}

// plus builds e+: like e*, but enters e first, so e runs at least once.
//
//	--> e --> split --> (dangling)
//	    ^       |
//	    +-------+
func (c *compiler) plus(e frag) frag {
	s := c.newState(opSplit)
	s.Out = e.start
	patch(e.out, s)
	return frag{start: e.start, out: []**State{&s.Out1}, nullable: e.nullable}
}

// quest builds e?: a split that either goes through e or skips it.
//
//	--> split --> e --> (dangling)
//	      \
//	       +--> (dangling)
func (c *compiler) quest(e frag) frag {
	s := c.newState(opSplit)
	s.Out = e.start
	return frag{start: s, out: join(e.out, []**State{&s.Out1}), nullable: true}
}

// join returns a new slice holding a then b. It never appends to a in place,
// so two fragments can never share (and overwrite) one backing array.
func join(a, b []**State) []**State {
	out := make([]**State, 0, len(a)+len(b))
	out = append(out, a...)
	return append(out, b...)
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
		case opClass:
			fmt.Fprintf(&b, "%d class %s -> %d\n", s.id, s.Class, s.Out.id)
		case opNop:
			fmt.Fprintf(&b, "%d nop -> %d\n", s.id, s.Out.id)
		case opBegin:
			fmt.Fprintf(&b, "%d begin -> %d\n", s.id, s.Out.id)
		case opEnd:
			fmt.Fprintf(&b, "%d end -> %d\n", s.id, s.Out.id)
		case opSplit:
			fmt.Fprintf(&b, "%d split -> %d, %d\n", s.id, s.Out.id, s.Out1.id)
		case opMatch:
			fmt.Fprintf(&b, "%d match\n", s.id)
		}
	}
	return b.String()
}
