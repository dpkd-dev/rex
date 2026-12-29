package regex

import (
	"regexp"
	"strings"
	"testing"
)

// The benchmarks run each case twice, once with rex and once with Go's
// regexp, so their results sit next to each other:
//
//	go test -run '^$' -bench . -benchmem ./internal/regex
//
// Only one engine's results matter in isolation, but comparing them shows
// where the gaps are and why. Go's regexp also simulates NFAs, so it has the
// same linear-time guarantee; its extra speed comes from optimizations rex
// doesn't have yet, such as scanning for a literal prefix with a fast string
// search, stopping early on anchored patterns, reusing match memory between
// calls, and a one-pass or backtracking engine for small cases.

// text builds n bytes of English-like text with no digits, punctuation or
// "tion", so patterns using those only match where a case adds a match on
// purpose. (It is a pangram, so any pattern of letters alone would match
// early and not measure a full scan.)
func text(n int) string {
	const words = "the quick brown fox jumps over the lazy dog while it is raining "
	return strings.Repeat(words, n/len(words)+1)[:n]
}

var benchCases = []struct {
	name    string
	pattern string
	input   string
}{
	// Short inputs: the cost per call (setup and allocation) dominates.
	{"short/literal", "fox", "the quick brown fox"},
	{"short/no match", "cat", "the quick brown fox"},

	// 64 KB inputs: the cost per byte dominates.
	{"64KB/literal, no match", "xyz", text(64 << 10)},
	{"64KB/literal at end", "needle", text(64<<10) + "needle"},
	{"64KB/alternation", "cat|bird|needle", text(64<<10) + "needle"},
	{"64KB/class and plus", "[0-9]+", text(64<<10) + "12345"},
	{"64KB/word then suffix", `\w+tion`, text(64<<10) + " station"},
	{"64KB/dot star, no match", "h.*!", text(64 << 10)},
	{"64KB/anchored, no match", "^xyz", text(64 << 10)},
	{"64KB/email-like", `[\w.]+@\w+\.\w+`, text(64<<10) + " me@example.com"},

	// Patterns that take exponential time when backtracking. Both engines
	// stay linear.
	{"pathological/(a*)*b", "(a*)*b", strings.Repeat("a", 30)},
	{"pathological/a?ⁿaⁿ", strings.Repeat("a?", 30) + strings.Repeat("a", 30), strings.Repeat("a", 30)},
	{"pathological/(x+x+)+y", "(x+x+)+y", strings.Repeat("x", 30)},
}

func BenchmarkMatchString(b *testing.B) {
	for _, bc := range benchCases {
		re := MustCompile(bc.pattern)
		std := regexp.MustCompile(bc.pattern)
		// Check the engines agree, so we never benchmark a wrong answer.
		if re.MatchString(bc.input) != std.MatchString(bc.input) {
			b.Fatalf("%s: rex and regexp disagree", bc.name)
		}
		b.Run(bc.name+"/rex", func(b *testing.B) {
			b.SetBytes(int64(len(bc.input))) // report MB/s
			for b.Loop() {
				re.MatchString(bc.input)
			}
		})
		b.Run(bc.name+"/regexp", func(b *testing.B) {
			b.SetBytes(int64(len(bc.input)))
			for b.Loop() {
				std.MatchString(bc.input)
			}
		})
	}
}

// BenchmarkFindAll measures finding every match, as the CLI does to colour
// matches. Many short matches mean many separate searches.
func BenchmarkFindAll(b *testing.B) {
	input := text(16 << 10)
	for _, pattern := range []string{"o", `\w+`, "the|fox|dog"} {
		re := MustCompile(pattern)
		std := regexp.MustCompile(pattern)
		b.Run(pattern+"/rex", func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			for b.Loop() {
				re.FindAllStringIndex(input, -1)
			}
		})
		b.Run(pattern+"/regexp", func(b *testing.B) {
			b.SetBytes(int64(len(input)))
			for b.Loop() {
				std.FindAllStringIndex(input, -1)
			}
		})
	}
}

// BenchmarkIgnoreCase measures a case-insensitive search. With case folded
// at parse time, rex pays nothing extra while matching; only Compile does.
func BenchmarkIgnoreCase(b *testing.B) {
	input := text(64<<10) + "NEEDLE"
	re, err := CompileOptions("needle", Options{IgnoreCase: true})
	if err != nil {
		b.Fatal(err)
	}
	std := regexp.MustCompile("(?i)needle")
	b.Run("rex", func(b *testing.B) {
		b.SetBytes(int64(len(input)))
		for b.Loop() {
			re.MatchString(input)
		}
	})
	b.Run("regexp", func(b *testing.B) {
		b.SetBytes(int64(len(input)))
		for b.Loop() {
			std.MatchString(input)
		}
	})
}

// BenchmarkCompile measures parsing and compiling, including the large
// expansion of a counted repetition.
func BenchmarkCompile(b *testing.B) {
	for _, pattern := range []string{`[\w.]+@\w+\.\w+`, "a{1000}", "x{2,500}"} {
		b.Run(pattern+"/rex", func(b *testing.B) {
			for b.Loop() {
				MustCompile(pattern)
			}
		})
		b.Run(pattern+"/regexp", func(b *testing.B) {
			for b.Loop() {
				regexp.MustCompile(pattern)
			}
		})
	}
}
