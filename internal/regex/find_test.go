package regex

import (
	"reflect"
	"regexp"
	"testing"
)

var findTests = []struct {
	name    string
	pattern string
	input   string
	want    []int // nil means no match
}{
	{"no match", "z", "abc", nil},
	{"literal", "b", "abc", []int{1, 2}},
	{"first of several", "a", "banana", []int{1, 2}},
	{"empty pattern", "", "abc", []int{0, 0}},
	{"empty input", "a*", "", []int{0, 0}},

	// Leftmost: the match that starts earliest wins, even if another
	// alternative is preferred. b|ab could match "b" at 2, but "ab"
	// starts at 1.
	{"leftmost beats preferred alternative", "b|ab", "xab", []int{1, 3}},
	{"leftmost beats longer", "abc|b", "xbabc", []int{1, 2}},

	// First: among matches at the leftmost start, the first alternative
	// wins, even if a later one would be longer. This is where
	// leftmost-first (Perl, Go) differs from leftmost-longest (POSIX).
	{"first alternative wins", "a|ab", "ab", []int{0, 1}},
	{"first alternative wins, reversed", "ab|a", "ab", []int{0, 2}},
	{"first alternative wins in a group", "(a|ab)(c|bcd)", "abcd", []int{0, 4}},

	// Greedy: quantifiers take as much as they can.
	{"star is greedy", "a*", "aaa", []int{0, 3}},
	{"plus is greedy", "a+", "baaab", []int{1, 4}},
	{"quest is greedy", "ab?", "abb", []int{0, 2}},
	{"count range is greedy", "a{2,3}", "aaaa", []int{0, 3}},
	{"dot star is greedy", "a.*b", "a1b2b3", []int{0, 5}},
	{"dot star stops at newline", ".*", "ab\ncd", []int{0, 2}},

	// An empty match at the start beats a longer match further on.
	{"empty match is leftmost", "a*", "baaa", []int{0, 0}},
	{"quest can match empty", "x?", "abc", []int{0, 0}},

	// A star whose body can match empty. Found by FuzzCompare: the body's
	// preferred empty path must leave the loop, not vanish.
	{"star of empty-first alternation", "(|a)*", "a", []int{0, 0}},
	{"star of empty-first alternation, later", "(|a)*b", "aab", []int{0, 3}},
	{"star of empty-last alternation", "(a|)*", "aa", []int{0, 2}},
	{"star of nullable concat", "(a?b?)*", "abba", []int{0, 4}},
	{"star of anchor", "(^)*a", "a", []int{0, 1}},
	{"star of star", "(a*)*", "aa", []int{0, 2}},

	// Anchors
	{"caret", "^a", "aaa", []int{0, 1}},
	{"dollar", "a$", "aaa", []int{2, 3}},
	{"dollar alone", "$", "abc", []int{3, 3}},
	{"anchored, no match", "^b", "ab", nil},

	// Offsets are in bytes, not runes.
	{"after multi-byte runes", "b", "日本b", []int{6, 7}},
	{"multi-byte match", "本+", "日本本x", []int{3, 9}},
	{"invalid UTF-8 byte", ".", "\xff", []int{0, 1}},
}

func TestFindStringIndex(t *testing.T) {
	for _, tc := range findTests {
		t.Run(tc.name, func(t *testing.T) {
			got := MustCompile(tc.pattern).FindStringIndex(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("FindStringIndex(%q, %q) = %v, want %v", tc.pattern, tc.input, got, tc.want)
			}
			checkAgainstStdlib(t, tc.pattern, tc.input)
		})
	}
}

func TestFindAllStringIndex(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		input   string
		n       int
		want    [][]int // nil means no matches
	}{
		{"no match", "z", "abc", -1, nil},
		{"every match", "a", "banana", -1, [][]int{{1, 2}, {3, 4}, {5, 6}}},
		{"at most n", "a", "banana", 2, [][]int{{1, 2}, {3, 4}}},
		{"n is zero", "a", "banana", 0, nil},
		{"non-overlapping", "aa", "aaaaa", -1, [][]int{{0, 2}, {2, 4}}},
		{"adjacent matches", "a|b", "abc", -1, [][]int{{0, 1}, {1, 2}}},
		{"numbers", `\d+`, "a1b22c333", -1, [][]int{{1, 2}, {3, 5}, {6, 9}}},

		// Empty matches: one at each rune boundary, but not one touching
		// the end of the previous match.
		{"empty pattern", "", "abc", -1, [][]int{{0, 0}, {1, 1}, {2, 2}, {3, 3}}},
		{"empty pattern, multi-byte", "", "日本", -1, [][]int{{0, 0}, {3, 3}, {6, 6}}},
		{"empty pattern, empty input", "", "", -1, [][]int{{0, 0}}},
		{"star", "a*", "baaab", -1, [][]int{{0, 0}, {1, 4}, {5, 5}}},
		{"star, all match", "a*", "aaa", -1, [][]int{{0, 3}}},

		// ^ matches only at the real start, not where a later search begins.
		{"caret once", "^a", "aaa", -1, [][]int{{0, 1}}},
		{"dollar once", "a$", "aaa", -1, [][]int{{2, 3}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := MustCompile(tc.pattern).FindAllStringIndex(tc.input, tc.n)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("FindAllStringIndex(%q, %q, %d) = %v, want %v", tc.pattern, tc.input, tc.n, got, tc.want)
			}
			if std := regexp.MustCompile(tc.pattern).FindAllStringIndex(tc.input, tc.n); !reflect.DeepEqual(got, std) {
				t.Errorf("FindAllStringIndex(%q, %q, %d) = %v, but regexp says %v", tc.pattern, tc.input, tc.n, got, std)
			}
		})
	}
}
