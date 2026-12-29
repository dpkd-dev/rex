package regex

import (
	"reflect"
	"regexp"
	"testing"
)

// checkAgainstStdlib checks that rex and Go's regexp package agree on pattern
// and input: whether it matches, where the leftmost match is, and where all
// the matches are. regexp is used only here, in tests, as a reference.
func checkAgainstStdlib(t *testing.T, pattern, input string) {
	t.Helper()
	std := regexp.MustCompile(pattern)
	re := MustCompile(pattern)
	if got, want := re.MatchString(input), std.MatchString(input); got != want {
		t.Errorf("MatchString(%q, %q) = %v, but regexp says %v", pattern, input, got, want)
	}
	if got, want := re.FindStringIndex(input), std.FindStringIndex(input); !reflect.DeepEqual(got, want) {
		t.Errorf("FindStringIndex(%q, %q) = %v, but regexp says %v", pattern, input, got, want)
	}
	if got, want := re.FindAllStringIndex(input, -1), std.FindAllStringIndex(input, -1); !reflect.DeepEqual(got, want) {
		t.Errorf("FindAllStringIndex(%q, %q, -1) = %v, but regexp says %v", pattern, input, got, want)
	}
}
