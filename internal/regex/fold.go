package regex

import (
	"slices"
	"sync"
	"unicode"
)

// Case-insensitive matching is done entirely at parse time, by "case
// folding": each literal becomes a class of all its case variants, and each
// class grows to include the case variants of its members. The compiler and
// matcher never learn that case was ignored, so they need no changes, and
// matching is exactly as fast as before.
//
// The other approach, lowercasing the pattern and the input, is wrong for
// Unicode. Some runes have more than two case forms: 'k', 'K' and the Kelvin
// sign 'K' (U+212A) all match each other, as do 'σ', 'ς' and 'Σ'. Go's
// unicode.SimpleFold walks such a group (an "orbit") one rune at a time:
// SimpleFold('K') = 'k', SimpleFold('k') = 'K' (U+212A), SimpleFold('K') = 'K'.

// foldOrbit returns r and all runes that match it when case is ignored.
func foldOrbit(r rune) []rune {
	orbit := []rune{r}
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		orbit = append(orbit, f)
	}
	return orbit
}

// foldLiteral returns the node for literal rune r when case is ignored: a
// class of its case variants, or the literal itself if it has none (like '1').
func foldLiteral(r rune) Node {
	orbit := foldOrbit(r)
	if len(orbit) == 1 {
		return Literal{R: r}
	}
	ranges := make([]runeRange, len(orbit))
	for i, f := range orbit {
		ranges[i] = runeRange{f, f}
	}
	return Class{Ranges: newClass(ranges)}
}

// foldClass returns c plus the case variants of every rune in c.
//
// Only about 3,000 runes have case variants, but a class like [\x00-\x{10FFFF}]
// spans 1.1 million runes. So foldClass only visits the runes of c that are
// in foldable, the set of runes with variants.
func foldClass(c charClass) charClass {
	ranges := slices.Clone([]runeRange(c)) // never append into the caller's array
	for _, f := range foldable() {
		for _, r := range c {
			lo, hi := max(r.Lo, f.Lo), min(r.Hi, f.Hi)
			for x := lo; x <= hi; x++ {
				for _, v := range foldOrbit(x)[1:] {
					ranges = append(ranges, runeRange{v, v})
				}
			}
		}
	}
	return newClass(ranges)
}

// foldable returns the runes that have at least one other case variant. It is
// computed once, on first use, by asking unicode.SimpleFold about every rune
// (about 25ms). Computing it, rather than hard-coding the range, means it stays
// right when Go updates its Unicode tables.
var foldable = sync.OnceValue(func() charClass {
	var ranges []runeRange
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.SimpleFold(r) != r {
			ranges = append(ranges, runeRange{r, r})
		}
	}
	return newClass(ranges)
})
