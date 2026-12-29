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
	src string
	pos int // byte offset of the next unread rune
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

// parseAtom parses a single literal rune, '.', or a parenthesized group.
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
		p.pos += size
		n, err := p.parseAlt()
		if err != nil {
			return nil, err
		}
		if !p.peek(')') {
			return nil, p.errorAt(open, "missing closing )")
		}
		p.pos++
		// Groups don't capture yet, so a group is just the node inside it.
		return n, nil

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

// peek reports whether the next byte is b. Every metacharacter is ASCII, and
// in UTF-8 an ASCII byte never appears inside a multi-byte rune, so checking
// one byte is enough.
func (p *parser) peek(b byte) bool {
	return p.pos < len(p.src) && p.src[p.pos] == b
}

// errorf reports an error at the current position. Milestone M4 replaces this
// with a dedicated ParseError type that callers can inspect with errors.As.
func (p *parser) errorf(format string, args ...any) error {
	return p.errorAt(p.pos, format, args...)
}

// errorAt reports an error at byte offset pos.
func (p *parser) errorAt(pos int, format string, args ...any) error {
	return fmt.Errorf("rex: parse error at offset %d: %s", pos, fmt.Sprintf(format, args...))
}
