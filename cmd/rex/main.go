// Command rex searches files for lines that match a regular expression, like
// grep, using the from-scratch engine in internal/regex.
//
//	rex [flags] PATTERN [FILE...]
//
// Run "rex -h" for the flags.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dpkd-dev/rex/internal/regex"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is the whole program, with its inputs and outputs passed in, and the
// exit status returned instead of calling os.Exit. That way tests can run it
// with strings as input and buffers as output, without starting a process.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cfg, err := parseArgs(args)
	if errors.Is(err, errHelp) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "rex: %v\nRun 'rex -h' for help.\n", err)
		return 2
	}

	re, err := regex.CompileOptions(cfg.pattern, regex.Options{IgnoreCase: cfg.ignoreCase})
	if err != nil {
		reportPatternError(stderr, err)
		return 2
	}

	files := cfg.files
	if len(files) == 0 {
		files = []string{"-"}
	}
	// Buffering stdout matters: without it, every line is a separate write
	// system call, which is much slower on large inputs.
	out := bufio.NewWriter(stdout)
	s := &searcher{
		re:        re,
		cfg:       cfg,
		out:       out,
		color:     cfg.color == "always" || cfg.color == "auto" && colorAuto(stdout),
		showNames: len(files) > 1,
	}

	selected, failed := false, false
	for _, name := range files {
		found, err := s.searchFile(name, stdin)
		selected = selected || found
		if err != nil {
			// Flush first, so the error appears after the lines printed
			// before it, then carry on with the other files, as grep does.
			out.Flush()
			fmt.Fprintf(stderr, "rex: %v\n", err)
			failed = true
		}
	}
	if err := out.Flush(); err != nil {
		fmt.Fprintf(stderr, "rex: %v\n", err)
		return 2
	}
	switch {
	case failed:
		return 2
	case selected:
		return 0
	default:
		return 1
	}
}

// reportPatternError prints a parse error with a caret under the problem:
//
//	rex: invalid pattern: missing closing )
//	  ab(c
//	    ^
func reportPatternError(w io.Writer, err error) {
	var pe *regex.ParseError
	if !errors.As(err, &pe) {
		fmt.Fprintf(w, "rex: %v\n", err)
		return
	}
	// Offset is in bytes; the caret needs a column in runes.
	col := utf8.RuneCountInString(pe.Pattern[:pe.Offset])
	fmt.Fprintf(w, "rex: invalid pattern: %s\n  %s\n  %s^\n", pe.Msg, pe.Pattern, strings.Repeat(" ", col))
}

// ANSI escape sequences for colour. These are grep's default colours: bold
// red matches, magenta file names, green line numbers, cyan separators.
const (
	colorMatch = "\x1b[01;31m"
	colorFile  = "\x1b[35m"
	colorLine  = "\x1b[32m"
	colorSep   = "\x1b[36m"
	colorReset = "\x1b[m"
)

// colorAuto reports whether --color=auto should use colour: only when w is a
// terminal, so escape codes never end up in a file or another program's
// input, and the user hasn't opted out with NO_COLOR (https://no-color.org)
// or a terminal that can't show colour.
func colorAuto(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
}

// searcher holds what's needed to search and print each file.
type searcher struct {
	re        *regex.Regexp
	cfg       config
	out       *bufio.Writer
	color     bool
	showNames bool // prefix lines with the file name
}

// searchFile searches one file, or stdin for "-", and reports whether any
// line was printed.
func (s *searcher) searchFile(name string, stdin io.Reader) (bool, error) {
	if name == "-" {
		return s.search(stdin, "(standard input)")
	}
	f, err := os.Open(name)
	if err != nil {
		return false, err
	}
	defer f.Close()
	return s.search(f, name)
}

// search prints the selected lines of r.
//
// It reads with bufio.Reader.ReadString rather than bufio.Scanner, because
// Scanner fails on lines longer than its buffer (64 KB by default), and a
// search tool shouldn't give up on a file because one line is long.
func (s *searcher) search(r io.Reader, name string) (bool, error) {
	br := bufio.NewReader(r)
	found := false
	for lineNo := 1; ; lineNo++ {
		line, err := br.ReadString('\n')
		if line != "" {
			// The last line may have no newline; it is still a line.
			text := strings.TrimSuffix(line, "\n")
			if s.searchLine(name, lineNo, text) {
				found = true
			}
		}
		if err == io.EOF {
			return found, nil
		}
		if err != nil {
			return found, err
		}
	}
}

// searchLine prints the line if it is selected, and reports whether it was.
func (s *searcher) searchLine(name string, lineNo int, text string) bool {
	var matches [][]int
	var ok bool
	if s.color && !s.cfg.invert {
		// To colour the matches we need where they are, not just whether
		// there is one.
		matches = s.re.FindAllStringIndex(text, -1)
		ok = len(matches) > 0
	} else {
		ok = s.re.MatchString(text) // can stop at the first match
	}
	if ok == s.cfg.invert {
		return false
	}

	if s.showNames {
		s.paint(colorFile, name)
		s.paint(colorSep, ":")
	}
	if s.cfg.lineNumber {
		s.paint(colorLine, strconv.Itoa(lineNo))
		s.paint(colorSep, ":")
	}
	prev := 0
	for _, m := range matches {
		if m[0] == m[1] {
			continue // nothing to colour in an empty match
		}
		s.out.WriteString(text[prev:m[0]])
		s.paint(colorMatch, text[m[0]:m[1]])
		prev = m[1]
	}
	s.out.WriteString(text[prev:])
	s.out.WriteByte('\n')
	return true
}

// paint writes text, in the given colour if colour is on.
func (s *searcher) paint(color, text string) {
	if !s.color {
		s.out.WriteString(text)
		return
	}
	s.out.WriteString(color)
	s.out.WriteString(text)
	s.out.WriteString(colorReset)
}
