package regex

// machine holds the working memory for one run of the NFA simulation.
//
// Instead of trying one path through the NFA and backing up when it fails
// (backtracking), the simulation follows every possible path at once: it keeps
// the *set* of states the NFA could be in, and advances the whole set by one
// input rune at a time. Each rune is looked at once, and the set never holds a
// state twice, so the work is at most len(input) × number of states.
type machine struct {
	prog *prog

	// seen[id] == gen means state id is already in the list being built.
	// Bumping gen at each step "clears" the whole slice in O(1), with no loop.
	//
	// This is kept here, per match, rather than as a field on State, so that
	// one compiled Regexp can be used by many goroutines at once.
	seen []int
	gen  int

	matched bool
}

func newMachine(p *prog) *machine {
	// gen starts at 1 so the zeroed seen slice means "not seen yet".
	return &machine{prog: p, seen: make([]int, len(p.states)), gen: 1}
}

// add puts s into list, first following any arrows that consume no input, so
// that list only ever holds states that are waiting for a rune (or opMatch).
// The set of states reachable this way is called the "epsilon closure".
//
// The seen check also stops infinite loops: once quantifiers exist, epsilon
// arrows can form a cycle, and add will visit each state at most once per step.
func (m *machine) add(list []*State, s *State) []*State {
	if m.seen[s.id] == m.gen {
		return list
	}
	m.seen[s.id] = m.gen
	switch s.Op {
	case opNop:
		return m.add(list, s.Out)
	case opSplit:
		// Follow both branches; neither consumes input, so the split itself
		// never goes in the list. Out first, so it keeps its priority.
		list = m.add(list, s.Out)
		return m.add(list, s.Out1)
	case opMatch:
		m.matched = true
	}
	return append(list, s)
}

// consumes reports whether state s accepts rune r as its next input. Only
// states that read input (opRune, opAny, opClass) can return true; the others
// never sit in a state list waiting for input, except opMatch, which takes none.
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

// match reports whether the NFA matches anywhere in input.
func (p *prog) match(input string) bool {
	m := newMachine(p)
	clist := m.add(nil, p.start) // states we're in now
	var nlist []*State           // states we'll be in after the next rune

	// range over a string decodes UTF-8, so r is a whole rune, not a byte.
	for _, r := range input {
		if m.matched {
			return true
		}
		m.gen++
		nlist = nlist[:0]
		for _, s := range clist {
			if s.consumes(r) {
				nlist = m.add(nlist, s.Out)
			}
		}
		// Unanchored search: a match may begin at any position, so we also
		// start a fresh attempt at the next position. Because it joins the
		// same set, this costs no extra pass over the input.
		nlist = m.add(nlist, p.start)

		// Reuse both slices' memory instead of allocating each step.
		clist, nlist = nlist, clist
	}
	return m.matched
}
