package regex

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// parser is a recursive-descent parser: one method per grammar rule, each
// calling the rule below it. The full grammar (lowest precedence first) will be:
//
//	alt    := concat ('|' concat)*
//	concat := repeat*
//	repeat := atom ('*' | '+' | '?' | '{n,m}')?
//	atom   := literal | '.' | '(' alt ')' | '[' class ']' | escape | '^' | '$'
//
// Precedence comes from the call order: parseAlt calls parseConcat, which
// calls parseRepeat, which calls parseAtom. So in "ab|cd", parseConcat has
// already grouped "ab" and "cd" before parseAlt sees the '|', giving (ab)|(cd)
// rather than a(b|c)d.
type parser struct {
	src   string
	pos   int // byte offset of the next unread rune
	depth int // how many groups we are inside

	foldCase bool // ignore case: see fold.go
}

// maxDepth limits how deeply groups can nest. Each level of nesting is a level
// of recursion in the parser and the compiler, so without a limit a pattern of
// a million '(' could exhaust memory. Go's regexp uses the same limit.
const maxDepth = 1000

// ParseError describes a pattern that could not be parsed.
//
// It is a struct, not just a string, so a caller can use errors.As to get the
// offset, for example to point at the problem in the pattern.
type ParseError struct {
	Pattern string // the whole pattern
	Offset  int    // byte offset in Pattern where the problem is
	Msg     string // what is wrong, without the offset
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("rex: parse error at offset %d: %s", e.Offset, e.Msg)
}

// parse turns a pattern into an AST.
func parse(pattern string) (Node, error) {
	return parseOptions(pattern, Options{})
}

// parseOptions turns a pattern into an AST, applying opts.
func parseOptions(pattern string, opts Options) (Node, error) {
	p := &parser{src: pattern, foldCase: opts.IgnoreCase}
	n, err := p.parseAlt()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.src) {
		// parseAlt only stops early at a ')' with no matching '('.
		return nil, p.errorf("unexpected )")
	}
	return n, nil
}

// parseAlt parses alternatives separated by '|'.
func (p *parser) parseAlt() (Node, error) {
	first, err := p.parseConcat()
	if err != nil {
		return nil, err
	}
	subs := []Node{first}
	for p.peek('|') {
		p.pos++
		n, err := p.parseConcat()
		if err != nil {
			return nil, err
		}
		subs = append(subs, n)
	}
	if len(subs) == 1 {
		return first, nil
	}
	return Alternate{Subs: subs}, nil
}

// parseConcat parses a sequence of repeats. It stops at the end of the pattern,
// or at '|' or ')', which belong to the levels above it.
func (p *parser) parseConcat() (Node, error) {
	var subs []Node
	for p.pos < len(p.src) && !p.peek('|') && !p.peek(')') {
		n, err := p.parseRepeat()
		if err != nil {
			return nil, err
		}
		subs = append(subs, n)
	}
	switch len(subs) {
	case 0:
		return Empty{}, nil
	case 1:
		return subs[0], nil
	default:
		return Concat{Subs: subs}, nil
	}
}

// parseRepeat parses an atom followed by an optional quantifier: *, +, ? or
// a count such as {2,5}.
//
// Quantifiers are postfix and bind tighter than concatenation, so "ab*" is
// a(b*), not (ab)*. That falls out of calling parseRepeat from parseConcat.
func (p *parser) parseRepeat() (Node, error) {
	n, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	opStart := p.pos
	min, max, ok := p.parseQuantifier()
	if !ok {
		return n, nil
	}
	switch {
	case min == 0 && max == -1 && p.src[opStart] == '*':
		n = Star{Sub: n}
	case min == 1 && max == -1 && p.src[opStart] == '+':
		n = Plus{Sub: n}
	case min == 0 && max == 1 && p.src[opStart] == '?':
		n = Quest{Sub: n}
	default:
		if min > maxRepeat || max > maxRepeat || max >= 0 && min > max {
			return nil, p.errorAt(opStart, "invalid repeat count %s", p.src[opStart:p.pos])
		}
		r := Repeat{Sub: n, Min: min, Max: max}
		if !repeatIsValid(r, maxRepeat) {
			return nil, p.errorAt(opStart, "invalid repeat count %s", p.src[opStart:p.pos])
		}
		n = r
	}

	// A second quantifier is an error, as in Go's regexp. "a**" means
	// nothing useful, and "a*?" is a non-greedy quantifier, which rex
	// doesn't support. Rejecting these keeps rex from silently giving
	// different answers than other engines.
	opEnd := p.pos
	if p.peek('?') {
		return nil, p.errorf("non-greedy quantifier %s? is not supported", p.src[opStart:opEnd])
	}
	if _, _, ok := p.parseQuantifier(); ok {
		return nil, p.errorAt(opEnd, "invalid nested repetition operator %s", p.src[opStart:p.pos])
	}
	return n, nil
}

// maxRepeat is the largest count allowed in {n,m}, as in Go's regexp. Counted
// repetition is expanded into copies (see Repeat), so the limit bounds the size
// of the NFA.
const maxRepeat = 1000

// repeatIsValid reports whether nested counted repetitions in n multiply to
// at most limit. Without this check, (a{1000}){1000} would expand to a million
// copies of a. This is the same rule as Go's regexp, so rex accepts exactly
// the counts that Go does.
func repeatIsValid(n Node, limit int) bool {
	switch n := n.(type) {
	case Repeat:
		m := n.Max
		if m == 0 {
			return true
		}
		if m < 0 {
			m = n.Min
		}
		if m > limit {
			return false
		}
		if m > 0 {
			limit /= m
		}
		return repeatIsValid(n.Sub, limit)
	case Star:
		return repeatIsValid(n.Sub, limit)
	case Plus:
		return repeatIsValid(n.Sub, limit)
	case Quest:
		return repeatIsValid(n.Sub, limit)
	case Concat:
		for _, sub := range n.Subs {
			if !repeatIsValid(sub, limit) {
				return false
			}
		}
	case Alternate:
		for _, sub := range n.Subs {
			if !repeatIsValid(sub, limit) {
				return false
			}
		}
	}
	return true
}

// parseQuantifier parses a quantifier at the current position, if there is
// one, and returns its bounds; max is -1 for "no upper bound". If there is no
// quantifier, it returns ok == false and doesn't move.
//
// '{' starts a quantifier only if what follows has the form {n}, {n,} or
// {n,m}. Otherwise it is a literal '{': "a{", "a{x}" and "a{,3}" are all plain
// text. This matches Go's regexp (and Perl), and lets patterns use '{' freely
// when they don't mean a count.
func (p *parser) parseQuantifier() (min, max int, ok bool) {
	if p.pos >= len(p.src) {
		return 0, 0, false
	}
	switch p.src[p.pos] {
	case '*':
		p.pos++
		return 0, -1, true
	case '+':
		p.pos++
		return 1, -1, true
	case '?':
		p.pos++
		return 0, 1, true
	case '{':
		min, max, end, ok := parseCount(p.src, p.pos)
		if !ok {
			return 0, 0, false
		}
		p.pos = end
		return min, max, true
	}
	return 0, 0, false
}

// parseCount parses {n}, {n,} or {n,m} starting at the '{' at s[pos]. It
// returns the bounds (max is -1 for {n,}) and the offset just past the '}'.
// A number too large to store is returned as -1 (to be rejected by the caller
// as an invalid count), rather than overflowing.
func parseCount(s string, pos int) (min, max, end int, ok bool) {
	i := pos + 1
	min, i, ok = parseInt(s, i)
	if !ok {
		return 0, 0, 0, false
	}
	max = min
	if i < len(s) && s[i] == ',' {
		i++
		if i < len(s) && s[i] == '}' {
			max = -1
		} else if max, i, ok = parseInt(s, i); !ok {
			return 0, 0, 0, false
		} else if max < 0 {
			min = -1 // too large: mark the whole count invalid
		}
	}
	if i >= len(s) || s[i] != '}' {
		return 0, 0, 0, false
	}
	if min < 0 {
		// Report too-large numbers as a count above the limit.
		min = maxRepeat + 1
	}
	return min, max, i + 1, true
}

// parseInt parses a decimal number at s[i:]. Leading zeros are not allowed
// (so "a{01}" is literal text, as in Go). Numbers of 1e8 or more return -1.
func parseInt(s string, i int) (n, end int, ok bool) {
	start := i
	for i < len(s) && '0' <= s[i] && s[i] <= '9' {
		i++
	}
	if i == start || s[start] == '0' && i-start > 1 {
		return 0, start, false
	}
	for _, c := range s[start:i] {
		if n >= 1e8 {
			return -1, i, true
		}
		n = n*10 + int(c-'0')
	}
	return n, i, true
}

// parseAtom parses a single literal rune, '.', an escape, a character class,
// an anchor (^ or $), or a parenthesized group. A ']' outside a class is a literal, as in Go.
func (p *parser) parseAtom() (Node, error) {
	r, size := utf8.DecodeRuneInString(p.src[p.pos:])
	if r == utf8.RuneError && size == 1 {
		return nil, p.errorf("invalid UTF-8")
	}
	switch {
	case r == '.':
		p.pos += size
		return Any{}, nil

	case r == '(':
		// A group starts the grammar over from the top (parseAlt), which is
		// what lets '|' appear inside parentheses.
		open := p.pos
		p.depth++
		if p.depth > maxDepth {
			return nil, p.errorf("groups nested more than %d deep", maxDepth)
		}
		p.pos += size
		n, err := p.parseAlt()
		if err != nil {
			return nil, err
		}
		if !p.peek(')') {
			return nil, p.errorAt(open, "missing closing )")
		}
		p.pos++
		p.depth--
		// Groups don't capture yet, so a group is just the node inside it.
		return n, nil

	case r == '\\':
		r, class, err := p.parseEscape()
		if err != nil {
			return nil, err
		}
		if class != nil {
			return Class{Ranges: class}, nil
		}
		return p.literal(r), nil

	case r == '[':
		return p.parseClass()

	case r == '^':
		p.pos += size
		return Begin{}, nil

	case r == '$':
		p.pos += size
		return End{}, nil

	case r == '*' || r == '+' || r == '?':
		// parseRepeat consumes quantifiers after an atom, so one here has
		// nothing before it: "*a", "(*a)" or "a|*b".
		return nil, p.errorf("missing argument to repetition operator %c", r)

	case r == '{':
		// A '{' that forms a count has nothing to repeat here: "{2}a".
		// Any other '{' is a literal.
		if _, _, end, ok := parseCount(p.src, p.pos); ok {
			return nil, p.errorf("missing argument to repetition operator %s", p.src[p.pos:end])
		}
	}
	p.pos += size
	return p.literal(r), nil
}

// literal returns the node for a literal rune: a Literal, or with case
// folding on, possibly a class of its case variants.
func (p *parser) literal(r rune) Node {
	if p.foldCase {
		return foldLiteral(r)
	}
	return Literal{R: r}
}

// parseClass parses a bracketed character class such as [a-z_] or [^0-9],
// starting at the '['.
//
// Inside brackets the usual metacharacters lose their meaning: [.*] matches a
// dot or a star. Only these are special:
//
//   - '^' first means "not": [^abc]
//   - ']' ends the class, except as the very first item: []a] holds ] and a
//   - '-' between two items makes a range, except first or last: [a-] holds a and -
//   - '\' starts an escape, including \d \w \s
func (p *parser) parseClass() (Node, error) {
	open := p.pos
	p.pos++ // the '['
	negated := false
	if p.peek('^') {
		negated = true
		p.pos++
	}
	var ranges []runeRange
	for first := true; ; first = false {
		if p.pos >= len(p.src) {
			return nil, p.errorAt(open, "missing closing ]")
		}
		if p.peek(']') && !first {
			p.pos++
			break
		}
		if strings.HasPrefix(p.src[p.pos:], "[:") {
			// Go's regexp supports POSIX classes like [[:alpha:]]. Parsing
			// that as ordinary characters would silently match the wrong
			// things, so reject it instead.
			return nil, p.errorf("POSIX character classes like [:alpha:] are not supported")
		}

		itemStart := p.pos
		lo, class, err := p.parseClassChar()
		if err != nil {
			return nil, err
		}
		// A '-' makes a range unless it is the last thing before ']'.
		isRange := p.peek('-') && p.pos+1 < len(p.src) && p.src[p.pos+1] != ']'
		if class != nil {
			if isRange { // [\d-z] has no sensible meaning
				p.pos++ // the '-'
				if _, _, err := p.parseClassChar(); err != nil {
					return nil, err
				}
				return nil, p.errorAt(itemStart, "invalid character class range %s", p.src[itemStart:p.pos])
			}
			ranges = append(ranges, class...)
			continue
		}
		hi := lo
		if isRange {
			p.pos++ // the '-'
			hi, class, err = p.parseClassChar()
			if err != nil {
				return nil, err
			}
			if class != nil || hi < lo {
				return nil, p.errorAt(itemStart, "invalid character class range %s", p.src[itemStart:p.pos])
			}
		}
		ranges = append(ranges, runeRange{lo, hi})
	}

	c := newClass(ranges)
	// Fold before negating: with case ignored, [^a] means "neither a nor A".
	// Negating first would give "not a", which contains A, and folding that
	// would add a back.
	if p.foldCase {
		c = foldClass(c)
	}
	if negated {
		c = c.negate()
	}
	return Class{Ranges: c}, nil
}

// parseClassChar parses one item inside brackets: a rune or an escape. For a
// shorthand escape such as \d, it returns the class instead of a rune.
func (p *parser) parseClassChar() (rune, charClass, error) {
	r, size := utf8.DecodeRuneInString(p.src[p.pos:])
	if r == utf8.RuneError && size == 1 {
		return 0, nil, p.errorf("invalid UTF-8")
	}
	if r == '\\' {
		return p.parseEscape()
	}
	p.pos += size
	return r, nil, nil
}

// parseEscape parses a backslash escape, such as \. or \n, starting at the
// backslash. It returns the rune the escape stands for, or for a shorthand
// class such as \d, the class.
func (p *parser) parseEscape() (rune, charClass, error) {
	start := p.pos
	p.pos++ // the backslash
	if p.pos >= len(p.src) {
		return 0, nil, p.errorAt(start, "trailing backslash at end of pattern")
	}
	r, size := utf8.DecodeRuneInString(p.src[p.pos:])
	p.pos += size

	// Any ASCII punctuation can be escaped to mean itself, not just the
	// metacharacters. So \- and \/ are fine even though - and / aren't
	// special: a user who isn't sure whether a character is special can
	// always escape it safely. Letters and digits are different: \d, \b
	// and \1 have (or could later get) special meanings, so an unknown one
	// is an error rather than a literal.
	if r < utf8.RuneSelf && !isAlnum(r) {
		return r, nil, nil
	}
	switch r {
	case 'a':
		return '\a', nil, nil
	case 'f':
		return '\f', nil, nil
	case 'n':
		return '\n', nil, nil
	case 'r':
		return '\r', nil, nil
	case 't':
		return '\t', nil, nil
	case 'v':
		return '\v', nil, nil
	case 'd':
		return 0, p.shorthand(digitClass, false), nil
	case 'D':
		return 0, p.shorthand(digitClass, true), nil
	case 'w':
		return 0, p.shorthand(wordClass, false), nil
	case 'W':
		return 0, p.shorthand(wordClass, true), nil
	case 's':
		return 0, p.shorthand(spaceClass, false), nil
	case 'S':
		return 0, p.shorthand(spaceClass, true), nil
	}
	return 0, nil, p.errorAt(start, "invalid escape sequence %s", p.src[start:p.pos])
}

// shorthand returns a shorthand class such as \w, folded if case is ignored,
// and then negated for the uppercase forms such as \W. Folding matters for
// \w: it adds the Kelvin sign K and the long s ſ, which fold to k and s.
func (p *parser) shorthand(c charClass, negated bool) charClass {
	if p.foldCase {
		c = foldClass(c)
	}
	if negated {
		c = c.negate()
	}
	return c
}

func isAlnum(r rune) bool {
	return '0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}

// peek reports whether the next byte is b. Every metacharacter is ASCII, and
// in UTF-8 an ASCII byte never appears inside a multi-byte rune, so checking
// one byte is enough.
func (p *parser) peek(b byte) bool {
	return p.pos < len(p.src) && p.src[p.pos] == b
}

// errorf returns a *ParseError at the current position.
func (p *parser) errorf(format string, args ...any) error {
	return p.errorAt(p.pos, format, args...)
}

// errorAt returns a *ParseError at byte offset pos.
func (p *parser) errorAt(pos int, format string, args ...any) error {
	return &ParseError{Pattern: p.src, Offset: pos, Msg: fmt.Sprintf(format, args...)}
}
