package regex

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// metaChars are characters with special meaning in regex syntax. Until each one
// is implemented, the parser rejects it rather than silently treating it as a
// literal, which would give wrong answers instead of a clear error.
const metaChars = `\+*?[]{}^$`

// parser is a recursive-descent parser: one method per grammar rule, each
// calling the rule below it. The full grammar (lowest precedence first) will be:
//
//	alt    := concat ('|' concat)*
//	concat := repeat*
//	repeat := atom ('*' | '+' | '?' | '{n,m}')?
//	atom   := literal | '.' | '(' alt ')' | '[' class ']' | escape | '^' | '$'
//
// Precedence comes from the call order: parseAlt calls parseConcat, which calls
// parseRepeat, which calls parseAtom. So in "ab|cd", parseConcat has already grouped "ab" and "cd" before
// parseAlt sees the '|', giving (ab)|(cd) rather than a(b|c)d.
//
// For now repeat has no {n,m}, and atoms are literals, '.' or groups.
type parser struct {
	src   string
	pos   int // byte offset of the next unread rune
	depth int // how many groups we are inside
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
	p := &parser{src: pattern}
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

// parseRepeat parses an atom followed by an optional quantifier: *, + or ?.
//
// Quantifiers are postfix and bind tighter than concatenation, so "ab*" is
// a(b*), not (ab)*. That falls out of calling parseRepeat from parseConcat.
func (p *parser) parseRepeat() (Node, error) {
	n, err := p.parseAtom()
	if err != nil {
		return nil, err
	}
	if p.pos >= len(p.src) {
		return n, nil
	}
	op := p.src[p.pos]
	switch op {
	case '*':
		n = Star{Sub: n}
	case '+':
		n = Plus{Sub: n}
	case '?':
		n = Quest{Sub: n}
	default:
		return n, nil
	}
	p.pos++

	// A second quantifier is an error, as in Go's regexp. "a**" means
	// nothing useful, and "a*?" is a non-greedy quantifier, which rex
	// doesn't support. Rejecting these keeps rex from silently giving
	// different answers than other engines.
	if p.peek('?') {
		return nil, p.errorf("non-greedy quantifier %s? is not supported", string(op))
	}
	if p.peek('*') || p.peek('+') {
		return nil, p.errorf("invalid nested repetition operator %s", p.src[p.pos-1:p.pos+1])
	}
	return n, nil
}

// parseAtom parses a single literal rune, '.', an escape, or a parenthesized
// group.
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
		r, err := p.parseEscape()
		if err != nil {
			return nil, err
		}
		return Literal{R: r}, nil

	case r == '*' || r == '+' || r == '?':
		// parseRepeat consumes quantifiers after an atom, so one here has
		// nothing before it: "*a", "(*a)" or "a|*b".
		return nil, p.errorf("missing argument to repetition operator %c", r)

	case strings.ContainsRune(metaChars, r):
		return nil, p.errorf("%q is not supported yet", r)
	}
	p.pos += size
	return Literal{R: r}, nil
}

// parseEscape parses a backslash escape, such as \. or \n, starting at the
// backslash, and returns the rune it stands for.
func (p *parser) parseEscape() (rune, error) {
	start := p.pos
	p.pos++ // the backslash
	if p.pos >= len(p.src) {
		return 0, p.errorAt(start, "trailing backslash at end of pattern")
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
		return r, nil
	}
	switch r {
	case 'a':
		return '\a', nil
	case 'f':
		return '\f', nil
	case 'n':
		return '\n', nil
	case 'r':
		return '\r', nil
	case 't':
		return '\t', nil
	case 'v':
		return '\v', nil
	}
	return 0, p.errorAt(start, "invalid escape sequence %s", p.src[start:p.pos])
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
