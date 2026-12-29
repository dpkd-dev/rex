package regex

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		want    string
	}{
		{"empty pattern", "", "empty"},
		{"single literal", "a", "'a'"},
		{"concatenation", "abc", "cat{'a','b','c'}"},
		{"multi-byte rune is one literal", "é", "'é'"},
		{"mixed widths", "aé日", "cat{'a','é','日'}"},
		{"punctuation that isn't special", "a,b", "cat{'a',',','b'}"},
		{"space", "a b", "cat{'a',' ','b'}"},
		{"dot alone", ".", "any"},
		{"dot between literals", "a.c", "cat{'a',any,'c'}"},
		{"several dots", "...", "cat{any,any,any}"},
		{"dot next to multi-byte rune", "é.", "cat{'é',any}"},

		// Alternation and grouping
		{"two alternatives", "a|b", "alt{'a','b'}"},
		{"three alternatives are one flat node", "a|b|c", "alt{'a','b','c'}"},
		{"concat binds tighter than bar", "ab|cd", "alt{cat{'a','b'},cat{'c','d'}}"},
		{"group around one literal", "(a)", "'a'"},
		{"nested groups", "((a))", "'a'"},
		{"group inside concat", "a(b|c)d", "cat{'a',alt{'b','c'},'d'}"},
		{"group of a concat", "(ab)c", "cat{cat{'a','b'},'c'}"},
		{"group as an alternative", "(a|b)|c", "alt{alt{'a','b'},'c'}"},
		{"two groups", "(a|b)(c|d)", "cat{alt{'a','b'},alt{'c','d'}}"},
		{"dot as an alternative", ".|a", "alt{any,'a'}"},
		{"empty group", "()", "empty"},
		{"empty right alternative", "a|", "alt{'a',empty}"},
		{"empty left alternative", "|a", "alt{empty,'a'}"},
		{"bar alone", "|", "alt{empty,empty}"},
		{"empty alternative in group", "(|a)b", "cat{alt{empty,'a'},'b'}"},
		{"multi-byte alternatives", "é|日", "alt{'é','日'}"},

		// Quantifiers
		{"star", "a*", "star{'a'}"},
		{"plus", "a+", "plus{'a'}"},
		{"quest", "a?", "quest{'a'}"},
		{"quantifier binds tighter than concat", "ab*", "cat{'a',star{'b'}}"},
		{"quantifier on a group", "(ab)*", "star{cat{'a','b'}}"},
		{"quantifier binds tighter than bar", "a|b*", "alt{'a',star{'b'}}"},
		{"quantifier on dot", ".*", "star{any}"},
		{"quantifier on multi-byte rune", "é+", "plus{'é'}"},
		{"quantified group of a quantifier", "(a*)*", "star{star{'a'}}"},
		{"quantifier on empty group", "()*", "star{empty}"},
		{"several quantified atoms", "a*b+c?", "cat{star{'a'},plus{'b'},quest{'c'}}"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n, err := parse(tc.pattern)
			if err != nil {
				t.Fatalf("parse(%q) returned error: %v", tc.pattern, err)
			}
			if got := n.String(); got != tc.want {
				t.Errorf("parse(%q) = %s, want %s", tc.pattern, got, tc.want)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		wantMsg string // the error message must contain this
	}{
		{"invalid UTF-8", "a\xffb", "offset 1: invalid UTF-8"},

		// Unbalanced parentheses. A missing ')' is reported where its '('
		// is, because that is where the user needs to look.
		{"open paren alone", "(", "offset 0: missing closing )"},
		{"unclosed group", "(a", "offset 0: missing closing )"},
		{"unclosed inner group", "a((b)", "offset 1: missing closing )"},
		{"unclosed group after bar", "a|(b", "offset 2: missing closing )"},
		{"close paren alone", ")", "offset 0: unexpected )"},
		{"unopened group", "a)", "offset 1: unexpected )"},
		{"extra close paren", "(a))", "offset 3: unexpected )"},
		{"close paren after bar", "a|)", "offset 2: unexpected )"},

		// Quantifiers with nothing to repeat
		{"star alone", "*", "offset 0: missing argument to repetition operator *"},
		{"plus at start", "+a", "offset 0: missing argument to repetition operator +"},
		{"quest after open paren", "(?a)", "offset 1: missing argument to repetition operator ?"},
		{"star after bar", "a|*b", "offset 2: missing argument to repetition operator *"},

		// Quantifier on a quantifier
		{"star star", "a**", "offset 2: invalid nested repetition operator **"},
		{"plus star", "a+*", "offset 2: invalid nested repetition operator +*"},
		{"quest plus", "a?+", "offset 2: invalid nested repetition operator ?+"},
		{"non-greedy star", "a*?", "offset 2: non-greedy quantifier *? is not supported"},
		{"non-greedy quest", "a??", "offset 2: non-greedy quantifier ?? is not supported"},

		// Metacharacters are rejected until their milestone implements them.
		{"brackets not supported yet", "[a]", "'[' is not supported yet"},
		{"braces not supported yet", "a{2}", "'{' is not supported yet"},
		{"caret not supported yet", "^a", "'^' is not supported yet"},
		{"dollar not supported yet", "a$", "'$' is not supported yet"},
		{"backslash not supported yet", `\.`, `'\\' is not supported yet`},
		{"unsupported inside a group", "(a[)", "offset 2: '[' is not supported yet"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n, err := parse(tc.pattern)
			if err == nil {
				t.Fatalf("parse(%q) = %s, want an error containing %q", tc.pattern, n, tc.wantMsg)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("parse(%q) error = %q, want it to contain %q", tc.pattern, err, tc.wantMsg)
			}
			if _, err := Compile(tc.pattern); err == nil {
				t.Errorf("Compile(%q) succeeded, want an error", tc.pattern)
			}
		})
	}
}
