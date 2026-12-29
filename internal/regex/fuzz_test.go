package regex

import (
	"reflect"
	"regexp"
	"testing"
	"unicode/utf8"
)

// FuzzCompare is a differential test: it feeds random patterns and inputs to
// both rex and Go's regexp, and fails if they disagree.
//
// Table tests only check the cases someone thought of. A fuzzer starts from
// the seed cases below and mutates them (flipping bytes, splicing pieces
// together), keeping any input that reaches new code paths. Having a trusted
// reference implementation means we don't need to know the right answer for
// each random input, only that the two engines must agree.
//
// "go test" runs just the seeds, as ordinary test cases. To fuzz for real:
//
//	go test -fuzz=FuzzCompare -fuzztime=60s ./internal/regex
//
// Any failing input is saved under testdata/fuzz/FuzzCompare and from then on
// is run by plain "go test" too, as a regression test.
func FuzzCompare(f *testing.F) {
	for _, tc := range matchTests {
		f.Add(tc.pattern, tc.input)
	}
	for _, tc := range findTests {
		f.Add(tc.pattern, tc.input)
	}

	f.Fuzz(func(t *testing.T, pattern, input string) {
		// Long inputs only slow the fuzzer down without finding new bugs.
		if len(pattern) > 64 || len(input) > 256 {
			return
		}
		std, stdErr := regexp.Compile(pattern)
		re, err := Compile(pattern)

		// rex supports a subset of Go's syntax, so Go accepting a pattern
		// that rex rejects is expected. The reverse would mean rex gives
		// meaning to a pattern that isn't valid regex syntax.
		if err == nil && stdErr != nil {
			t.Fatalf("rex accepts %q, but regexp rejects it: %v", pattern, stdErr)
		}
		if err != nil || stdErr != nil {
			return
		}

		if got, want := re.MatchString(input), std.MatchString(input); got != want {
			t.Fatalf("MatchString(%q, %q) = %v, but regexp says %v", pattern, input, got, want)
		}
		if got, want := re.FindStringIndex(input), std.FindStringIndex(input); !reflect.DeepEqual(got, want) {
			t.Fatalf("FindStringIndex(%q, %q) = %v, but regexp says %v", pattern, input, got, want)
		}
		if got, want := re.FindAllStringIndex(input, -1), std.FindAllStringIndex(input, -1); !reflect.DeepEqual(got, want) {
			t.Fatalf("FindAllStringIndex(%q, %q) = %v, but regexp says %v", pattern, input, got, want)
		}

		// A property that needs no reference: every match lies inside the
		// input and starts and ends on a rune boundary (or a byte, for
		// invalid UTF-8, which is decoded one byte at a time).
		for _, m := range re.FindAllStringIndex(input, -1) {
			if m[0] < 0 || m[0] > m[1] || m[1] > len(input) {
				t.Fatalf("match %v of %q in %q is out of range", m, pattern, input)
			}
			if utf8.ValidString(input) && (!utf8.RuneStart(byteAt(input, m[0])) || !utf8.RuneStart(byteAt(input, m[1]))) {
				t.Fatalf("match %v of %q in %q splits a rune", m, pattern, input)
			}
		}
	})
}

// FuzzCompareFold is FuzzCompare with case folding on: rex's IgnoreCase
// against regexp's (?i) flag.
func FuzzCompareFold(f *testing.F) {
	for _, tc := range foldTests {
		f.Add(tc.pattern, tc.input)
	}
	for _, tc := range matchTests {
		f.Add(tc.pattern, tc.input)
	}

	f.Fuzz(func(t *testing.T, pattern, input string) {
		if len(pattern) > 64 || len(input) > 256 {
			return
		}
		std, stdErr := regexp.Compile("(?i)" + pattern)
		re, err := CompileOptions(pattern, Options{IgnoreCase: true})
		if err == nil && stdErr != nil {
			t.Fatalf("rex accepts %q, but regexp rejects it: %v", pattern, stdErr)
		}
		if err != nil || stdErr != nil {
			return
		}
		if got, want := re.FindAllStringIndex(input, -1), std.FindAllStringIndex(input, -1); !reflect.DeepEqual(got, want) {
			t.Fatalf("FindAllStringIndex(%q, %q) with IgnoreCase = %v, but regexp (?i) says %v", pattern, input, got, want)
		}
	})
}

// byteAt returns s[i], or 0 (which is a rune start) at the end of s.
func byteAt(s string, i int) byte {
	if i == len(s) {
		return 0
	}
	return s[i]
}
