package regex

import "testing"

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
	}{
		{"invalid UTF-8", "a\xffb"},
		// Metacharacters are rejected until their milestone implements them.
		{"star not supported yet", "a*"},
		{"plus not supported yet", "a+"},
		{"question not supported yet", "a?"},
		{"bar not supported yet", "a|b"},
		{"parens not supported yet", "(a)"},
		{"brackets not supported yet", "[a]"},
		{"braces not supported yet", "a{2}"},
		{"caret not supported yet", "^a"},
		{"dollar not supported yet", "a$"},
		{"backslash not supported yet", `\.`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if n, err := parse(tc.pattern); err == nil {
				t.Errorf("parse(%q) = %s, want an error", tc.pattern, n)
			}
			if _, err := Compile(tc.pattern); err == nil {
				t.Errorf("Compile(%q) succeeded, want an error", tc.pattern)
			}
		})
	}
}
