package regex

import (
	"cmp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// runeRange is an inclusive range of runes, Lo through Hi.
type runeRange struct {
	Lo, Hi rune
}

// charClass is a set of runes, stored as a sorted list of ranges that don't
// overlap or touch. For example [a-cx0-9b] is stored as 0-9, a-c, x.
//
// Why ranges and not a bitset (one bit per rune)? Unicode has 1.1 million
// runes, so a bitset would be about 136 KB per class, and [^a] would be
// "everything but one bit". As ranges, [^a] is just two: 0 to '`' and 'b' to
// the last rune. Lookups are a binary search, O(log number of ranges).
//
// Keeping the list sorted and merged ("normalized") means two classes with the
// same runes always look the same, which makes testing and negation simple.
type charClass []runeRange

// Shorthand classes. These are ASCII only, as in Go's regexp and RE2, so \d
// matches 0-9 but not other scripts' digits, such as '٣'.
var (
	digitClass = charClass{{'0', '9'}}                                     // \d
	wordClass  = charClass{{'0', '9'}, {'A', 'Z'}, {'_', '_'}, {'a', 'z'}} // \w
	spaceClass = charClass{{'\t', '\n'}, {'\f', '\r'}, {' ', ' '}}         // \s: \t \n \f \r and space
)

// newClass builds a normalized class from ranges in any order, which may
// overlap. It doesn't modify ranges.
func newClass(ranges []runeRange) charClass {
	sorted := slices.Clone(ranges)
	slices.SortFunc(sorted, func(a, b runeRange) int { return cmp.Compare(a.Lo, b.Lo) })

	var c charClass
	for _, r := range sorted {
		// Merge into the previous range if they overlap or touch: a-c and
		// d-f become a-f. Ranges are sorted by Lo, so only the last one can
		// overlap the next.
		if n := len(c); n > 0 && r.Lo <= c[n-1].Hi+1 {
			c[n-1].Hi = max(c[n-1].Hi, r.Hi)
			continue
		}
		c = append(c, r)
	}
	return c
}

// negate returns the runes not in c: the gaps between its ranges.
func (c charClass) negate() charClass {
	var out charClass
	next := rune(0) // lowest rune not yet accounted for
	for _, r := range c {
		if r.Lo > next {
			out = append(out, runeRange{next, r.Lo - 1})
		}
		next = r.Hi + 1
	}
	if next <= unicode.MaxRune {
		out = append(out, runeRange{next, unicode.MaxRune})
	}
	return out
}

// contains reports whether r is in c, by binary search.
func (c charClass) contains(r rune) bool {
	// Find the first range that ends at or after r; r is in c if that
	// range also starts at or before r.
	i := sort.Search(len(c), func(i int) bool { return c[i].Hi >= r })
	return i < len(c) && c[i].Lo <= r
}

// String lists the ranges, such as 'a'-'z','_'.
func (c charClass) String() string {
	parts := make([]string, len(c))
	for i, r := range c {
		if r.Lo == r.Hi {
			parts[i] = strconv.QuoteRune(r.Lo)
		} else {
			parts[i] = strconv.QuoteRune(r.Lo) + "-" + strconv.QuoteRune(r.Hi)
		}
	}
	return strings.Join(parts, ",")
}
