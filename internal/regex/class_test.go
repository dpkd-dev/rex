package regex

import (
	"testing"
	"unicode"
)

func TestNewClass(t *testing.T) {
	tests := []struct {
		name   string
		ranges []runeRange
		want   string
	}{
		{"empty", nil, ""},
		{"one rune", []runeRange{{'a', 'a'}}, "'a'"},
		{"sorts", []runeRange{{'x', 'x'}, {'a', 'c'}}, "'a'-'c','x'"},
		{"merges overlapping", []runeRange{{'a', 'm'}, {'f', 'z'}}, "'a'-'z'"},
		{"merges touching", []runeRange{{'a', 'c'}, {'d', 'f'}}, "'a'-'f'"},
		{"keeps a gap", []runeRange{{'a', 'c'}, {'e', 'f'}}, "'a'-'c','e'-'f'"},
		{"range inside another", []runeRange{{'a', 'z'}, {'m', 'n'}}, "'a'-'z'"},
		{"duplicates", []runeRange{{'a', 'a'}, {'a', 'a'}}, "'a'"},
		{"merges a chain", []runeRange{{'e', 'e'}, {'a', 'b'}, {'c', 'd'}}, "'a'-'e'"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := newClass(tc.ranges).String(); got != tc.want {
				t.Errorf("newClass(%v) = %s, want %s", tc.ranges, got, tc.want)
			}
		})
	}
}

func TestNegate(t *testing.T) {
	tests := []struct {
		name  string
		class charClass
		want  string
	}{
		{"empty becomes everything", nil, `'\x00'-'\U0010ffff'`},
		{"everything becomes empty", charClass{{0, unicode.MaxRune}}, ""},
		{"one rune in the middle", charClass{{'b', 'b'}}, `'\x00'-'a','c'-'\U0010ffff'`},
		{"starts at zero", charClass{{0, 'a'}}, `'b'-'\U0010ffff'`},
		{"ends at max rune", charClass{{'b', unicode.MaxRune}}, `'\x00'-'a'`},
		{"two ranges", charClass{{'b', 'c'}, {'x', 'y'}}, `'\x00'-'a','d'-'w','z'-'\U0010ffff'`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.class.negate()
			if got.String() != tc.want {
				t.Errorf("negate(%s) = %s, want %s", tc.class, got, tc.want)
			}
			// Negating twice gives back the original.
			if back := got.negate(); back.String() != tc.class.String() {
				t.Errorf("negate(negate(%s)) = %s", tc.class, back)
			}
		})
	}
}

func TestContains(t *testing.T) {
	class := charClass{{'0', '9'}, {'A', 'Z'}, {'_', '_'}, {'a', 'z'}}
	tests := []struct {
		r    rune
		want bool
	}{
		{'0', true}, {'5', true}, {'9', true},
		{'/', false}, {':', false}, // just outside 0-9
		{'A', true}, {'Z', true}, {'@', false}, {'[', false},
		{'_', true}, {'^', false}, {'`', false},
		{'a', true}, {'z', true}, {'{', false},
		{0, false}, {unicode.MaxRune, false}, {'é', false},
	}
	for _, tc := range tests {
		t.Run(string(tc.r), func(t *testing.T) {
			if got := class.contains(tc.r); got != tc.want {
				t.Errorf("contains(%q) = %v, want %v", tc.r, got, tc.want)
			}
		})
	}
	if (charClass{}).contains('a') {
		t.Error("an empty class contains 'a'")
	}
}
