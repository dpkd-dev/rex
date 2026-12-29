package regex

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// metaChars are characters with special meaning in regex syntax. Until each one
// is implemented, the parser rejects it rather than silently treating it as a
// literal, which would give wrong answers instead of a clear error.
const metaChars = `\+*?()|[]{}^$`

// parser is a recursive-descent parser: one method per grammar rule, each
// calling the rule below it. The full grammar (lowest precedence first) will be:
//
//	alt    := concat ('|' concat)*
//	concat := repeat*
//	repeat := atom ('*' | '+' | '?' | '{n,m}')*
//	atom   := literal | '.' | '(' alt ')' | '[' class ']' | escape | '^' | '$'
//
// For now only concat exists, and atoms are literals or '.'.
type parser struct {
	src string
	pos int // byte offset of the next unread rune
}

// parse turns a pattern into an AST.
func parse(pattern string) (Node, error) {
	p := &parser{src: pattern}
	n, err := p.parseConcat()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.src) {
		// Can't happen yet, but will once ')' ends a concat early.
		return nil, p.errorf("unexpected %q", p.src[p.pos:])
	}
	return n, nil
}

// parseConcat parses a sequence of atoms.
func (p *parser) parseConcat() (Node, error) {
	var subs []Node
	for p.pos < len(p.src) {
		n, err := p.parseAtom()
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

// parseAtom parses a single literal rune or '.'.
func (p *parser) parseAtom() (Node, error) {
	r, size := utf8.DecodeRuneInString(p.src[p.pos:])
	if r == utf8.RuneError && size == 1 {
		return nil, p.errorf("invalid UTF-8")
	}
	if r == '.' {
		p.pos += size
		return Any{}, nil
	}
	if strings.ContainsRune(metaChars, r) {
		return nil, p.errorf("%q is not supported yet", r)
	}
	p.pos += size
	return Literal{R: r}, nil
}

// errorf reports an error at the current position. Milestone M4 replaces this
// with a dedicated ParseError type that callers can inspect with errors.As.
func (p *parser) errorf(format string, args ...any) error {
	return fmt.Errorf("rex: parse error at offset %d: %s", p.pos, fmt.Sprintf(format, args...))
}
