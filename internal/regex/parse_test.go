package regex

import (
	"errors"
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

		// Escapes
		{"escaped dot", `\.`, "'.'"},
		{"escaped star then plus", `\*+`, "plus{'*'}"},
		{"escaped backslash", `\\`, `'\\'`},
		{"escaped parens", `\(a\)`, "cat{'(','a',')'}"},
		{"escaped bar", `a\|b`, "cat{'a','|','b'}"},
		{"escaped non-special punctuation", `\-\/\,`, "cat{'-','/',','}"},
		{"escaped space", `\ `, "' '"},
		{"newline escape", `\n`, `'\n'`},
		{"tab escape", `\t`, `'\t'`},
		{"other control escapes", `\a\f\r\v`, `cat{'\a','\f','\r','\v'}`},

		// Character classes are stored sorted and merged, so these strings
		// also show the normalization.
		{"class of three letters merges", "[abc]", "class{'a'-'c'}"},
		{"class is sorted", "[ca]", "class{'a','c'}"},
		{"ranges and singles", "[a-z0-9_]", "class{'0'-'9','_','a'-'z'}"},
		{"overlapping ranges merge", "[a-mf-z]", "class{'a'-'z'}"},
		{"touching ranges merge", "[a-mn-z]", "class{'a'-'z'}"},
		{"duplicates merge", "[aaa]", "class{'a'}"},
		{"negated class", "[^a]", `class{'\x00'-'` + "`" + `','b'-'\U0010ffff'}`},
		{"close bracket first is literal", "[]a]", "class{']','a'}"},
		{"close bracket first after caret", "[^]a]", `class{'\x00'-'\\','^'-'` + "`" + `','b'-'\U0010ffff'}`},
		{"dash last is literal", "[a-]", "class{'-','a'}"},
		{"dash first is literal", "[-a]", "class{'-','a'}"},
		{"caret not first is literal", "[a^]", "class{'^','a'}"},
		{"metacharacters are literal in class", "[.*+?()|{}$]", "class{'$','('-'+','.','?','{'-'}'}"},
		{"open bracket in class", "[[]", "class{'['}"},
		{"escaped close bracket", `[\]]`, "class{']'}"},
		{"escaped dash", `[a\-z]`, "class{'-','a','z'}"},
		{"escape as range end", `[!-\/]`, "class{'!'-'/'}"},
		{"multi-byte range", "[é-ü]", "class{'é'-'ü'}"},
		{"quantified class", "[ab]+", "plus{class{'a'-'b'}}"},
		{"digit shorthand", `\d`, "class{'0'-'9'}"},
		{"word shorthand", `\w`, "class{'0'-'9','A'-'Z','_','a'-'z'}"},
		{"space shorthand", `\s`, `class{'\t'-'\n','\f'-'\r',' '}`},
		{"negated digit shorthand", `\D`, `class{'\x00'-'/',':'-'\U0010ffff'}`},
		{"shorthand in class", `[\dx]`, "class{'0'-'9','x'}"},
		{"negated shorthand in negated class", `[^\D]`, "class{'0'-'9'}"},
		{"close bracket outside class is literal", "a]", "cat{'a',']'}"},

		// Anchors
		{"caret", "^", "begin"},
		{"dollar", "$", "end"},
		{"anchored both ends", "^abc$", "cat{begin,'a','b','c',end}"},
		{"anchor in alternation", "^a|b$", "alt{cat{begin,'a'},cat{'b',end}}"},
		{"anchor in group", "(^|x)a", "cat{alt{begin,'x'},'a'}"},
		{"anchor in the middle", "a^b", "cat{'a',begin,'b'}"},
		{"quantified anchor", "^*a", "cat{star{begin},'a'}"},
		{"caret in class is not an anchor", "[$]", "class{'$'}"},
		{"escaped anchors", `\^\$`, "cat{'^','$'}"},

		// Counted repetition
		{"exact count", "a{3}", "rep{3,3,'a'}"},
		{"at least", "a{2,}", "rep{2,inf,'a'}"},
		{"between", "a{2,5}", "rep{2,5,'a'}"},
		{"zero count", "a{0}", "rep{0,0,'a'}"},
		{"count on a group", "(ab){2}", "rep{2,2,cat{'a','b'}}"},
		{"count binds tighter than concat", "ab{2}", "cat{'a',rep{2,2,'b'}}"},
		{"count at the limit", "a{1000}", "rep{1000,1000,'a'}"},
		{"nested counts at the limit", "(a{10}){100}", "rep{100,100,rep{10,10,'a'}}"},
		{"count of a class", "[0-9]{3}", "rep{3,3,class{'0'-'9'}}"},

		// A '{' that doesn't form a count is a literal, as in Go.
		{"lone open brace", "a{", "cat{'a','{'}"},
		{"brace with letters", "a{x}", "cat{'a','{','x','}'}"},
		{"brace with no min", "a{,3}", "cat{'a','{',',','3','}'}"},
		{"brace with leading zero", "a{01}", "cat{'a','{','0','1','}'}"},
		{"unclosed count", "a{2", "cat{'a','{','2'}"},
		{"bad upper bound", "a{2,x}", "cat{'a','{','2',',','x','}'}"},
		{"brace at start", "{", "'{'"},
		{"close brace alone", "}", "'}'"},
		{"brace after count", "a{2}{", "cat{rep{2,2,'a'},'{'}"},
		{"deep nesting within the limit", strings.Repeat("(", 1000) + "a" + strings.Repeat(")", 1000), "'a'"},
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
		name       string
		pattern    string
		wantOffset int
		wantMsg    string
	}{
		{"invalid UTF-8", "a\xffb", 1, "invalid UTF-8"},

		// Unbalanced parentheses. A missing ')' is reported where its '('
		// is, because that is where the user needs to look.
		{"open paren alone", "(", 0, "missing closing )"},
		{"unclosed group", "(a", 0, "missing closing )"},
		{"unclosed inner group", "a((b)", 1, "missing closing )"},
		{"unclosed group after bar", "a|(b", 2, "missing closing )"},
		{"close paren alone", ")", 0, "unexpected )"},
		{"unopened group", "a)", 1, "unexpected )"},
		{"extra close paren", "(a))", 3, "unexpected )"},
		{"close paren after bar", "a|)", 2, "unexpected )"},
		{"nesting too deep", strings.Repeat("(", 1001) + "a" + strings.Repeat(")", 1001), 1000, "groups nested more than 1000 deep"},

		// Quantifiers with nothing to repeat
		{"star alone", "*", 0, "missing argument to repetition operator *"},
		{"plus at start", "+a", 0, "missing argument to repetition operator +"},
		{"quest after open paren", "(?a)", 1, "missing argument to repetition operator ?"},
		{"star after bar", "a|*b", 2, "missing argument to repetition operator *"},

		// Quantifier on a quantifier
		{"star star", "a**", 2, "invalid nested repetition operator **"},
		{"plus star", "a+*", 2, "invalid nested repetition operator +*"},
		{"quest plus", "a?+", 2, "invalid nested repetition operator ?+"},
		{"non-greedy star", "a*?", 2, "non-greedy quantifier *? is not supported"},
		{"non-greedy quest", "a??", 2, "non-greedy quantifier ?? is not supported"},

		// Escapes
		{"trailing backslash", `\`, 0, "trailing backslash at end of pattern"},
		{"trailing backslash after literal", `ab\`, 2, "trailing backslash at end of pattern"},
		{"unknown letter escape", `a\q`, 1, `invalid escape sequence \q`},
		{"backreference", `(a)\1`, 3, `invalid escape sequence \1`},
		{"escaped non-ASCII rune", `\é`, 0, `invalid escape sequence \é`},
		{"word boundary not supported", `\b`, 0, `invalid escape sequence \b`},

		// Character classes
		{"open bracket alone", "[", 0, "missing closing ]"},
		{"empty brackets", "[]", 0, "missing closing ]"},
		{"empty negated brackets", "[^]", 0, "missing closing ]"},
		{"unclosed class", "x[abc", 1, "missing closing ]"},
		{"unclosed class inside a group", "(a[)", 2, "missing closing ]"},
		{"reversed range", "[z-a]", 1, "invalid character class range z-a"},
		{"shorthand as range start", `[\d-z]`, 1, `invalid character class range \d-z`},
		{"shorthand as range end", `[a-\d]`, 1, `invalid character class range a-\d`},
		{"POSIX class", "[[:alpha:]]", 1, "POSIX character classes like [:alpha:] are not supported"},
		{"unknown escape in class", `[a\q]`, 2, `invalid escape sequence \q`},
		{"trailing backslash in class", `[a\`, 2, "trailing backslash at end of pattern"},
		{"invalid UTF-8 in class", "[a\xff]", 2, "invalid UTF-8"},

		// Counted repetition
		{"count with nothing to repeat", "{2}", 0, "missing argument to repetition operator {2}"},
		{"count after bar", "a|{2,3}", 2, "missing argument to repetition operator {2,3}"},
		{"count above 1000", "a{1001}", 1, "invalid repeat count {1001}"},
		{"upper bound above 1000", "a{2,1001}", 1, "invalid repeat count {2,1001}"},
		{"min above max", "a{3,2}", 1, "invalid repeat count {3,2}"},
		{"huge count", "a{99999999999}", 1, "invalid repeat count {99999999999}"},
		{"nested counts multiply above 1000", "(a{1000}){2}", 9, "invalid repeat count {2}"},
		{"nested counts through a star", "(a{100}b*){11}", 10, "invalid repeat count {11}"},
		{"count then star", "a{2}*", 4, "invalid nested repetition operator {2}*"},
		{"star then count", "a*{2}", 2, "invalid nested repetition operator *{2}"},
		{"count then count", "a{2}{3}", 4, "invalid nested repetition operator {2}{3}"},
		{"non-greedy count", "a{2}?", 4, "non-greedy quantifier {2}? is not supported"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n, err := parse(tc.pattern)
			if err == nil {
				t.Fatalf("parse(%q) = %s, want an error", tc.pattern, n)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("parse(%q) error is %T, want *ParseError", tc.pattern, err)
			}
			if pe.Offset != tc.wantOffset || pe.Msg != tc.wantMsg {
				t.Errorf("parse(%q) error at offset %d: %q; want offset %d: %q",
					tc.pattern, pe.Offset, pe.Msg, tc.wantOffset, tc.wantMsg)
			}
			if pe.Pattern != tc.pattern {
				t.Errorf("ParseError.Pattern = %q, want %q", pe.Pattern, tc.pattern)
			}
			// Compile passes the same error through unchanged.
			if _, err := Compile(tc.pattern); !errors.As(err, &pe) {
				t.Errorf("Compile(%q) error = %v, want a *ParseError", tc.pattern, err)
			}
		})
	}
}

func TestParseErrorMessage(t *testing.T) {
	_, err := Compile("ab(")
	want := "rex: parse error at offset 2: missing closing )"
	if err == nil || err.Error() != want {
		t.Errorf("Compile(\"ab(\") error = %v, want %q", err, want)
	}
}
