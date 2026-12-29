package regex

import "unicode/utf8"

// Regexp is a compiled regular expression. It is safe for concurrent use:
// matching never modifies it.
type Regexp struct {
	pattern string
	prog    *prog
}

// Options change how a pattern is compiled. The zero value is the default.
type Options struct {
	// IgnoreCase makes letters match regardless of case, using Unicode
	// case folding: k matches k, K and the Kelvin sign K. It is the same as
	// starting a pattern with (?i) in Go's regexp.
	IgnoreCase bool
}

// Compile parses a pattern and compiles it to an NFA.
func Compile(pattern string) (*Regexp, error) {
	return CompileOptions(pattern, Options{})
}

// CompileOptions is like Compile, with options.
func CompileOptions(pattern string, opts Options) (*Regexp, error) {
	ast, err := parseOptions(pattern, opts)
	if err != nil {
		return nil, err
	}
	return &Regexp{pattern: pattern, prog: compile(ast)}, nil
}

// MustCompile is like Compile but panics if the pattern is invalid.
// It is meant for patterns fixed in the source code, such as in tests.
func MustCompile(pattern string) *Regexp {
	re, err := Compile(pattern)
	if err != nil {
		panic(err)
	}
	return re
}

// MatchString reports whether the pattern matches anywhere in s.
func (re *Regexp) MatchString(s string) bool {
	_, _, ok := re.prog.run(s, 0, true)
	return ok
}

// FindStringIndex returns the byte offsets [start, end) of the leftmost match
// in s, so the match is s[start:end]. It returns nil if there is no match.
func (re *Regexp) FindStringIndex(s string) []int {
	start, end, ok := re.prog.run(s, 0, false)
	if !ok {
		return nil
	}
	return []int{start, end}
}

// FindAllStringIndex returns the offsets of successive non-overlapping matches
// in s, at most n of them; n < 0 means all. It returns nil if there are none.
//
// Empty matches need care, or the search would never move forward. After an
// empty match, the search moves on by one rune. And an empty match right where
// the previous match ended is skipped: a* on "baaab" gives [0,0] [1,4] [5,5],
// not an extra [4,4]. These are the same rules as Go's regexp.
func (re *Regexp) FindAllStringIndex(s string, n int) [][]int {
	if n < 0 {
		n = len(s) + 1 // there can't be more matches than this
	}
	var matches [][]int
	prevEnd := -1
	for pos := 0; len(matches) < n && pos <= len(s); {
		start, end, ok := re.prog.run(s, pos, false)
		if !ok {
			break
		}
		accept := true
		if end == pos {
			// An empty match at pos. Skip it if it touches the previous
			// match, and move on one rune either way.
			if start == prevEnd {
				accept = false
			}
			if pos < len(s) {
				_, width := utf8.DecodeRuneInString(s[pos:])
				pos += width
			} else {
				pos++ // past the end, which stops the loop
			}
		} else {
			pos = end
		}
		prevEnd = end
		if accept {
			matches = append(matches, []int{start, end})
		}
	}
	return matches
}

// String returns the source pattern.
func (re *Regexp) String() string {
	return re.pattern
}
