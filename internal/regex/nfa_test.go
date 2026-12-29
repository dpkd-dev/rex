package regex

import "testing"

func TestCompile(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		want    string
	}{
		{
			name:    "empty pattern is a nop into match",
			pattern: "",
			want: "start 0\n" +
				"0 nop -> 1\n" +
				"1 match\n",
		},
		{
			name:    "single literal",
			pattern: "a",
			want: "start 0\n" +
				"0 rune 'a' -> 1\n" +
				"1 match\n",
		},
		{
			name:    "concatenation chains states",
			pattern: "abc",
			want: "start 0\n" +
				"0 rune 'a' -> 1\n" +
				"1 rune 'b' -> 2\n" +
				"2 rune 'c' -> 3\n" +
				"3 match\n",
		},
		{
			name:    "dot alone",
			pattern: ".",
			want: "start 0\n" +
				"0 any -> 1\n" +
				"1 match\n",
		},
		{
			name:    "dot between literals",
			pattern: "a.c",
			want: "start 0\n" +
				"0 rune 'a' -> 1\n" +
				"1 any -> 2\n" +
				"2 rune 'c' -> 3\n" +
				"3 match\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n, err := parse(tc.pattern)
			if err != nil {
				t.Fatalf("parse(%q): %v", tc.pattern, err)
			}
			if got := compile(n).dump(); got != tc.want {
				t.Errorf("compile(%q):\ngot:\n%s\nwant:\n%s", tc.pattern, got, tc.want)
			}
		})
	}
}
