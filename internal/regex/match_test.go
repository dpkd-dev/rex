package regex

import "testing"

func TestMatchString(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		input   string
		want    bool
	}{
		{"empty pattern, empty input", "", "", true},
		{"empty pattern matches anything", "", "abc", true},
		{"literal, empty input", "a", "", false},
		{"exact match", "abc", "abc", true},
		{"match at start", "ab", "abxx", true},
		{"match at end", "ab", "xxab", true},
		{"match in middle", "ab", "xabx", true},
		{"no match", "abc", "xyz", false},
		{"input shorter than pattern", "abc", "ab", false},
		{"partial match then failure", "abc", "abxabd", false},
		{"overlapping attempt", "aab", "aaab", true},
		{"retry after partial match", "abab", "ababab", true},
		{"case sensitive", "a", "A", false},
		{"multi-byte pattern", "é", "café", true},
		{"multi-byte input, ascii pattern", "fé", "café", true},
		{"CJK", "日本", "日本語", true},
		// Invalid UTF-8 input bytes decode as U+FFFD, one byte at a time,
		// the same way regexp handles them.
		{"invalid UTF-8 input before match", "a", "\xffa", true},
		{"invalid UTF-8 input, no match", "ab", "a\xffb", false},

		// '.'
		{"dot, empty input", ".", "", false},
		{"dot matches a letter", ".", "a", true},
		{"dot matches a space", ".", " ", true},
		{"dot matches a literal dot", ".", ".", true},
		{"dot does not match newline", ".", "\n", false},
		{"dot skips newline to find a rune", ".", "\nx", true},
		{"dot between literals", "a.c", "abc", true},
		{"dot needs exactly one rune", "a.c", "ac", false},
		{"dot is only one rune", "a.c", "abbc", false},
		{"dot does not cross newline", "a.c", "a\nc", false},
		{"dot in a longer line", "a.c", "xxaxcxx", true},
		{"two dots, one input rune", "..", "x", false},
		{"dot matches a multi-byte rune whole", "c.f", "cæf", true},
		{"dots count runes, not bytes", "...", "日本語", true},
		{"two dots, one multi-byte rune", "..", "é", false},
		{"dot matches an invalid UTF-8 byte", "a.b", "a\xffb", true},
		{"dot at end of pattern", "ab.", "ab", false},
		{"dot at start of pattern", ".b", "b", false},

		// Alternation
		{"bar, first alternative", "a|b", "a", true},
		{"bar, second alternative", "a|b", "b", true},
		{"bar, neither", "a|b", "c", false},
		{"bar, empty input", "a|b", "", false},
		{"words", "cat|dog", "hotdog", true},
		{"word prefix only", "cat|dog", "ca do", false},
		{"three alternatives, last one", "a|b|c", "xxc", true},
		{"alternatives sharing a prefix", "abc|abd", "abd", true},
		{"shared prefix, both fail late", "abc|abd", "abe", false},
		{"one alternative is a prefix of another", "ab|abc", "abc", true},
		{"identical alternatives", "a|a", "a", true},
		{"dot as an alternative skips newline", "a|.", "\n", false},
		{"multi-byte alternatives", "é|ü", "über", true},

		// Precedence: ab|cd means (ab)|(cd), not a(b|c)d.
		{"precedence, second whole alternative", "ab|cd", "xcd", true},
		{"precedence, not a(b|c)d", "ab|cd", "ac", false},

		// Grouping
		{"group in middle", "a(b|c)d", "acd", true},
		{"group in middle, other branch", "a(b|c)d", "abd", true},
		{"group needs the rest", "a(b|c)d", "ab", false},
		{"group, wrong branch", "a(b|c)d", "aed", false},
		{"two groups", "(a|b)(c|d)", "bd", true},
		{"two groups, wrong order", "(a|b)(c|d)", "da", false},
		{"nested groups", "((a|b)|c)d", "cd", true},
		{"duplicate states in one step", "(a|a)(a|a)", "aa", true},
		{"group around concat", "(ab)c", "abc", true},
		{"group around concat, split", "(ab)c", "acb", false},

		// Empty alternatives and groups match the empty string.
		{"empty group, empty input", "()", "", true},
		{"empty group in concat", "a()b", "ab", true},
		{"empty right alternative", "a|", "", true},
		{"empty right alternative, any input", "a|", "xyz", true},
		{"optional by empty alternative", "(|a)b", "b", true},
		{"optional by empty alternative, taken", "x(|a)b", "xab", true},
		{"optional by empty alternative, wrong rune", "x(|a)b", "xcb", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MustCompile(tc.pattern).MatchString(tc.input); got != tc.want {
				t.Errorf("MatchString(%q, %q) = %v, want %v", tc.pattern, tc.input, got, tc.want)
			}
			checkAgainstStdlib(t, tc.pattern, tc.input)
		})
	}
}

// TestConcurrentUse checks that one Regexp can be used from many goroutines.
// Run with -race to make this meaningful.
func TestConcurrentUse(t *testing.T) {
	re := MustCompile("abc")
	done := make(chan bool)
	for range 8 {
		go func() {
			for range 100 {
				if !re.MatchString("xxabcxx") || re.MatchString("xxabxx") {
					t.Error("wrong result under concurrent use")
				}
			}
			done <- true
		}()
	}
	for range 8 {
		<-done
	}
}
