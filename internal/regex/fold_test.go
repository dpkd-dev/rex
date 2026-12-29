package regex

import (
	"reflect"
	"regexp"
	"testing"
)

func TestFoldParse(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		want    string
	}{
		{"letter becomes a class", "a", "class{'A','a'}"},
		{"three-way orbit", "k", "class{'K','k','\u212a'}"}, // the last is the Kelvin sign
		{"Greek sigma", "σ", "class{'Σ','ς'-'σ'}"},
		{"digit has no case", "1", "'1'"},
		{"punctuation has no case", `\.`, "'.'"},
		{"range is folded", "[a-c]", "class{'A'-'C','a'-'c'}"},
		{"fold happens before negation", "[^a]", `class{'\x00'-'@','B'-'` + "`" + `','b'-'\U0010ffff'}`},
		{"digit shorthand has no case", `\d`, "class{'0'-'9'}"},
		{"word shorthand gains Kelvin and long s", `\w`, "class{'0'-'9','A'-'Z','_','a'-'z','ſ','\u212a'}"},
		{"dot is unchanged", ".", "any"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n, err := parseOptions(tc.pattern, Options{IgnoreCase: true})
			if err != nil {
				t.Fatalf("parse(%q): %v", tc.pattern, err)
			}
			if got := n.String(); got != tc.want {
				t.Errorf("parse(%q) = %s, want %s", tc.pattern, got, tc.want)
			}
		})
	}
}

var foldTests = []struct {
	name    string
	pattern string
	input   string
	want    []int // leftmost match, or nil
}{
	{"word in another case", "hello", "Say HeLLo!", []int{4, 9}},
	{"upper pattern, lower input", "HELLO", "hello", []int{0, 5}},
	{"range", "[a-z]+", "123ABC456", []int{3, 6}},
	{"upper range", "[A-Z]+", "abc", []int{0, 3}},
	{"negated class excludes both cases", "[^a]", "aA", nil},
	{"negated class, other letter", "[^a]+", "aAbB", []int{2, 4}},
	{"Kelvin sign", "k", "\u212a", []int{0, 3}},
	{"long s", "s", "ſ", []int{0, 2}},
	{"word shorthand matches Kelvin sign", `\w`, "\u212a", []int{0, 3}},
	{"non-word excludes Kelvin sign", `\W`, "\u212a", nil},
	{"sigma forms", "σ+", "ΣσςX", []int{0, 6}},
	{"accented letters", "café", "CAFÉ", []int{0, 5}},
	{"sharp s", "ß", "ẞ", []int{0, 3}},
	{"digits unchanged", `\d+`, "abc123", []int{3, 6}},
	{"alternation", "cat|dog", "HOTDOG", []int{3, 6}},
	{"count", "^ab{2}$", "ABB", []int{0, 3}},
	{"escaped letter control char", `a\tb`, "A\tB", []int{0, 3}},
}

func TestIgnoreCase(t *testing.T) {
	for _, tc := range foldTests {
		t.Run(tc.name, func(t *testing.T) {
			re, err := CompileOptions(tc.pattern, Options{IgnoreCase: true})
			if err != nil {
				t.Fatal(err)
			}
			got := re.FindStringIndex(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("FindStringIndex(%q, %q) = %v, want %v", tc.pattern, tc.input, got, tc.want)
			}
			// (?i) turns on case folding in Go's regexp.
			if std := regexp.MustCompile("(?i)" + tc.pattern).FindStringIndex(tc.input); !reflect.DeepEqual(got, std) {
				t.Errorf("FindStringIndex(%q, %q) = %v, but regexp (?i) says %v", tc.pattern, tc.input, got, std)
			}
		})
	}
}

// TestCaseSensitiveByDefault checks that folding is off unless asked for.
func TestCaseSensitiveByDefault(t *testing.T) {
	tests := []struct {
		pattern, input string
	}{
		{"a", "A"},
		{"[a-z]", "ABC"},
		{"k", "\u212a"},
	}
	for _, tc := range tests {
		t.Run(tc.pattern, func(t *testing.T) {
			if MustCompile(tc.pattern).MatchString(tc.input) {
				t.Errorf("MatchString(%q, %q) = true without IgnoreCase", tc.pattern, tc.input)
			}
		})
	}
}
