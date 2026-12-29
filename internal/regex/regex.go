package regex

// Regexp is a compiled regular expression. It is safe for concurrent use:
// matching never modifies it.
type Regexp struct {
	pattern string
	prog    *prog
}

// Compile parses a pattern and compiles it to an NFA.
func Compile(pattern string) (*Regexp, error) {
	ast, err := parse(pattern)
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
	return re.prog.match(s)
}

// String returns the source pattern.
func (re *Regexp) String() string {
	return re.pattern
}
