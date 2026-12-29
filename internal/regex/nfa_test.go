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
		{
			// Both alternatives' dangling arrows are patched to match.
			name:    "alternation is a split",
			pattern: "a|b",
			want: "start 2\n" +
				"0 rune 'a' -> 3\n" +
				"1 rune 'b' -> 3\n" +
				"2 split -> 0, 1\n" +
				"3 match\n",
		},
		{
			// Splits are chained from the right: split(a, split(b, c)).
			name:    "three alternatives chain two splits",
			pattern: "a|b|c",
			want: "start 4\n" +
				"0 rune 'a' -> 5\n" +
				"1 rune 'b' -> 5\n" +
				"2 rune 'c' -> 5\n" +
				"3 split -> 1, 2\n" +
				"4 split -> 0, 3\n" +
				"5 match\n",
		},
		{
			// Both branches of the group lead to the 'c' after it.
			name:    "group followed by literal",
			pattern: "(a|b)c",
			want: "start 2\n" +
				"0 rune 'a' -> 3\n" +
				"1 rune 'b' -> 3\n" +
				"2 split -> 0, 1\n" +
				"3 rune 'c' -> 4\n" +
				"4 match\n",
		},
		{
			name:    "empty alternative is a nop branch",
			pattern: "a|",
			want: "start 2\n" +
				"0 rune 'a' -> 3\n" +
				"1 nop -> 3\n" +
				"2 split -> 0, 1\n" +
				"3 match\n",
		},
		{
			// The split comes first; 'a' loops back to it.
			name:    "star loops through a split",
			pattern: "a*",
			want: "start 1\n" +
				"0 rune 'a' -> 1\n" +
				"1 split -> 0, 2\n" +
				"2 match\n",
		},
		{
			// Same loop as a*, but the NFA starts at 'a', not the split.
			name:    "plus starts with its operand",
			pattern: "a+",
			want: "start 0\n" +
				"0 rune 'a' -> 1\n" +
				"1 split -> 0, 2\n" +
				"2 match\n",
		},
		{
			// Both 'a' and the split's skip arrow lead to match.
			name:    "quest skips its operand",
			pattern: "a?",
			want: "start 1\n" +
				"0 rune 'a' -> 2\n" +
				"1 split -> 0, 2\n" +
				"2 match\n",
		},
		{
			name:    "class",
			pattern: "[a-c]x",
			want: "start 0\n" +
				"0 class 'a'-'c' -> 1\n" +
				"1 rune 'x' -> 2\n" +
				"2 match\n",
		},
		{
			name:    "anchors are states that consume nothing",
			pattern: "^a$",
			want: "start 0\n" +
				"0 begin -> 1\n" +
				"1 rune 'a' -> 2\n" +
				"2 end -> 3\n" +
				"3 match\n",
		},
		{
			// a{2,3} is expanded to aa(a)?, so the NFA has three copies of a.
			name:    "counted repetition is expanded",
			pattern: "a{2,3}",
			want: "start 0\n" +
				"0 rune 'a' -> 1\n" +
				"1 rune 'a' -> 3\n" +
				"2 rune 'a' -> 4\n" +
				"3 split -> 2, 4\n" +
				"4 match\n",
		},
		{
			name:    "star in the middle of a concat",
			pattern: "ab*c",
			want: "start 0\n" +
				"0 rune 'a' -> 2\n" +
				"1 rune 'b' -> 2\n" +
				"2 split -> 1, 3\n" +
				"3 rune 'c' -> 4\n" +
				"4 match\n",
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
