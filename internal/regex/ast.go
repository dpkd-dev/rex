// Package regex is a from-scratch regular expression engine.
//
// It works in three stages:
//
//	pattern --parse--> AST --compile--> Thompson NFA --simulate--> match?
//
// Each stage has its own file: ast.go and parse.go, nfa.go, match.go.
package regex

import (
	"fmt"
	"strconv"
	"strings"
)

// Node is a node in the abstract syntax tree (AST) of a parsed pattern.
//
// The AST describes what the pattern *means* ("a, then b"), independent of how
// we will match it. Keeping it separate from the NFA lets us test the parser on
// its own, and later rewrite parts of the tree (e.g. expanding a{3} to aaa)
// before compiling.
type Node interface {
	// String returns a compact, unambiguous form of the tree, used by tests.
	String() string
}

// Empty matches the empty string. It is the AST for the pattern "".
type Empty struct{}

// Literal matches exactly one rune.
type Literal struct {
	R rune
}

// Any matches any single rune except a newline ('\n'), like '.' in most
// regex flavors (including Go's, unless the s flag is set).
type Any struct{}

// Class matches any one rune in a character class, such as [a-z] or \d.
// Negated classes like [^a] are stored already negated, so the matcher never
// needs to know about negation.
type Class struct {
	Ranges charClass
}

// Begin matches the empty string at the start of the input (^).
type Begin struct{}

// End matches the empty string at the end of the input ($). Unlike Perl,
// it doesn't also match before a final newline; Go's regexp doesn't either.
type End struct{}

// Concat matches each of Subs in order. It always has at least two elements;
// the parser returns the single element itself instead of a one-element Concat.
type Concat struct {
	Subs []Node
}

// Alternate matches any one of Subs. It always has at least two elements.
// The order matters later: when two alternatives both match, the earlier one
// wins (leftmost-first, as in Perl and Go's regexp).
type Alternate struct {
	Subs []Node
}

// Star matches Sub zero or more times (Sub*).
type Star struct {
	Sub Node
}

// Plus matches Sub one or more times (Sub+).
type Plus struct {
	Sub Node
}

// Quest matches Sub zero or one time (Sub?).
type Quest struct {
	Sub Node
}

// Repeat matches Sub at least Min and at most Max times (Sub{Min,Max}).
// Max is -1 for no upper bound (Sub{Min,}).
type Repeat struct {
	Sub      Node
	Min, Max int
}

// expand rewrites a counted repetition using only concatenation, ? and *,
// which the compiler already knows how to build:
//
//	x{3}   = xxx
//	x{2,}  = xxx*
//	x{2,5} = xx(x(x(x)?)?)?
//
// The optional copies are nested, not written x?x?x?. Both match the same
// strings, but in x?x?x? the copies are independent, so "one x" can be
// matched by any of them, and once match positions matter (M8) that creates
// needless ambiguity. Nesting says "the 4th copy only if the 3rd matched".
//
// Rewriting a construct into simpler ones like this is called desugaring.
func (n Repeat) expand() Node {
	var subs []Node
	for range n.Min {
		subs = append(subs, n.Sub)
	}
	if n.Max == -1 {
		subs = append(subs, Star{Sub: n.Sub})
	} else if n.Max > n.Min {
		var opt Node = Quest{Sub: n.Sub}
		for range n.Max - n.Min - 1 {
			opt = Quest{Sub: Concat{Subs: []Node{n.Sub, opt}}}
		}
		subs = append(subs, opt)
	}
	switch len(subs) {
	case 0:
		return Empty{} // x{0} matches only the empty string
	case 1:
		return subs[0]
	default:
		return Concat{Subs: subs}
	}
}

func (Empty) String() string { return "empty" }

func (Any) String() string { return "any" }

func (Begin) String() string { return "begin" }
func (End) String() string   { return "end" }

func (n Class) String() string { return "class{" + n.Ranges.String() + "}" }

// Runes are quoted so that a literal ',' or '{' can't be confused with the
// punctuation of the String format.
func (n Literal) String() string { return strconv.QuoteRune(n.R) }

func (n Concat) String() string { return "cat{" + joinNodes(n.Subs) + "}" }

func (n Alternate) String() string { return "alt{" + joinNodes(n.Subs) + "}" }

func (n Star) String() string  { return "star{" + n.Sub.String() + "}" }
func (n Plus) String() string  { return "plus{" + n.Sub.String() + "}" }
func (n Quest) String() string { return "quest{" + n.Sub.String() + "}" }

func (n Repeat) String() string {
	max := "inf"
	if n.Max >= 0 {
		max = strconv.Itoa(n.Max)
	}
	return fmt.Sprintf("rep{%d,%s,%s}", n.Min, max, n.Sub)
}

func joinNodes(nodes []Node) string {
	parts := make([]string, len(nodes))
	for i, n := range nodes {
		parts[i] = n.String()
	}
	return strings.Join(parts, ",")
}
