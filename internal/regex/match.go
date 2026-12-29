package regex

import "unicode/utf8"

// thread is one path through the NFA: the state it is waiting in, and the byte
// offset where its match attempt began.
type thread struct {
	s     *State
	start int
}

// machine holds the working memory for one run of the NFA simulation.
//
// Instead of trying one path through the NFA and backing up when it fails
// (backtracking), the simulation follows every possible path at once: it keeps
// the list of threads the NFA could be running, and advances them all by one
// input rune at a time. Each rune is looked at once, and the list never holds
// two threads in the same state, so the work is at most len(input) × number of
// states.
//
// The list is kept in priority order, and this is what makes match positions
// come out right. This design is called a Pike VM, after Rob Pike, who used it
// in the sam editor. (See Russ Cox, "Regular Expression Matching: the Virtual
// Machine Approach", 2009.)
type machine struct {
	prog *prog

	// seen[id] == gen means state id is already in the list being built.
	// Bumping gen at each step "clears" the whole slice in O(1), with no loop.
	//
	// This is kept here, per match, rather than as a field on State, so that
	// one compiled Regexp can be used by many goroutines at once.
	seen []int
	gen  int

	// input and pos let add check zero-width assertions (^ and $): pos is
	// the byte offset that the list being built is waiting to read from.
	input string
	pos   int
}

func newMachine(p *prog, input string) *machine {
	// gen starts at 1 so the zeroed seen slice means "not seen yet".
	return &machine{prog: p, seen: make([]int, len(p.states)), gen: 1, input: input}
}

// add puts a thread in state s into list, first following any arrows that
// consume no input, so that list only ever holds threads waiting for a rune
// (or in opMatch). The states reachable this way are the "epsilon closure".
//
// The seen check does two jobs. It stops infinite loops, since epsilon arrows
// can form a cycle, as in (a*)*. And when two threads reach the same state,
// only the first one, which has higher priority, is kept: from here on both
// would do exactly the same thing, so the second can never win.
func (m *machine) add(list []thread, s *State, start int) []thread {
	if m.seen[s.id] == m.gen {
		return list
	}
	m.seen[s.id] = m.gen
	switch s.Op {
	case opNop:
		return m.add(list, s.Out, start)
	case opSplit:
		// Follow both branches; neither consumes input, so the split itself
		// never goes in the list. Out goes first, so its threads come
		// earlier in the list and win ties: in a|ab, a is preferred, and
		// in a*, another round of a is preferred over leaving the loop.
		list = m.add(list, s.Out, start)
		return m.add(list, s.Out1, start)
	case opBegin:
		// An assertion consumes no input: it either lets the thread
		// through right now, or the thread dies here.
		if m.pos == 0 {
			return m.add(list, s.Out, start)
		}
		return list
	case opEnd:
		if m.pos == len(m.input) {
			return m.add(list, s.Out, start)
		}
		return list
	}
	return append(list, thread{s, start})
}

// consumes reports whether state s accepts rune r as its next input. Only
// states that read input (opRune, opAny, opClass) can return true; the others
// never sit in a list waiting for input, except opMatch, which takes none.
func (s *State) consumes(r rune) bool {
	switch s.Op {
	case opRune:
		return s.R == r
	case opAny:
		return r != '\n'
	case opClass:
		return s.Class.contains(r)
	}
	return false
}

// run searches input, starting at byte offset from, and returns the leftmost
// match's start and end offsets. If earliest is true, it stops at the first
// match it finds, of any length; that is enough to answer "is there a match?".
//
// Which match is "the" match? Like Perl and Go's regexp, rex uses leftmost-
// first semantics: among matches starting at the leftmost possible offset, it
// picks the one a backtracking engine would find first, trying alternatives
// left to right and making quantifiers greedy. So a|ab on "ab" matches "a",
// while a+ on "aaa" matches all three.
//
// The thread list's order gives that for free:
//   - Threads that started earlier come first, because new threads are added
//     at the end of the list.
//   - Among threads with the same start, add puts the preferred branch first.
//
// When a thread reaches opMatch, every thread after it in the list has lower
// priority, so they are cut. Threads before it keep running, because they
// might still finish a higher-priority match, which then replaces this one.
func (p *prog) run(input string, from int, earliest bool) (start, end int, ok bool) {
	m := newMachine(p, input)
	m.pos = from
	clist := m.add(nil, p.start, from) // threads waiting at pos
	var nlist []thread                 // threads waiting after the next rune

	for pos := from; ; {
		// Decode one rune. An invalid byte decodes as U+FFFD with width 1,
		// the same as Go's regexp. At the end of input, width is 0.
		var r rune
		width := 0
		if pos < len(input) {
			r, width = utf8.DecodeRuneInString(input[pos:])
		}
		m.gen++
		m.pos = pos + width
		nlist = nlist[:0]
		for _, t := range clist {
			if t.s.Op == opMatch {
				start, end, ok = t.start, pos, true
				if earliest {
					return start, end, true
				}
				break // cut the lower-priority threads
			}
			if width > 0 && t.s.consumes(r) {
				nlist = m.add(nlist, t.s.Out, t.start)
			}
		}
		if width == 0 {
			break // end of input
		}
		// Unanchored search: a match may begin at any position, so also
		// start a new thread at the next position, with the lowest
		// priority. Once a match is found, a later start can't be
		// leftmost, so stop starting new threads.
		if !ok {
			nlist = m.add(nlist, p.start, pos+width)
		} else if len(nlist) == 0 {
			break // nothing can beat the match we have
		}
		// Reuse both slices' memory instead of allocating each step.
		clist, nlist = nlist, clist
		pos += width
	}
	return start, end, ok
}
