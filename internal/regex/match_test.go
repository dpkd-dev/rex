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
