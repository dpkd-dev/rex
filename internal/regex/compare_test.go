package regex

import (
	"regexp"
	"testing"
)

// checkAgainstStdlib checks that rex and Go's regexp package agree on whether
// pattern matches input. regexp is used only here, in tests, as a reference.
func checkAgainstStdlib(t *testing.T, pattern, input string) {
	t.Helper()
	want := regexp.MustCompile(pattern).MatchString(input)
	got := MustCompile(pattern).MatchString(input)
	if got != want {
		t.Errorf("MatchString(%q, %q) = %v, but regexp says %v", pattern, input, got, want)
	}
}
