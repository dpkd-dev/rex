package main

import (
	"errors"
	"fmt"
	"strings"
)

const usage = `usage: rex [flags] PATTERN [FILE...]

Search each FILE for lines that match PATTERN, and print them. With no FILE,
or when FILE is -, read standard input.

Flags:
  -i, --ignore-case     match letters regardless of case
  -n, --line-number     print each line's number before it
  -v, --invert-match    print the lines that do not match
      --color=WHEN      highlight matches: auto, always or never (default
                        auto: only when writing to a terminal and NO_COLOR is
                        not set); --color alone means always
  -h, --help            show this help

Short flags can be combined (-in), and flags may come before or after the
pattern. To use a pattern that starts with '-', put -- before it:
  rex -- -x file.txt

Exit status is 0 if any line was printed, 1 if none, and 2 on error.
`

// errHelp is returned by parseArgs when the user asks for help.
var errHelp = errors.New("help requested")

// config is the parsed command line.
type config struct {
	ignoreCase bool
	lineNumber bool
	invert     bool
	color      string // "auto", "always" or "never"
	pattern    string
	files      []string // empty means standard input
}

// parseArgs parses the command-line arguments (without the program name).
//
// Why not Go's flag package? It doesn't allow combined short flags (-in), and
// it stops at the first argument that isn't a flag, so "rex foo -n" would
// treat -n as a file name. grep users expect both to work, so rex parses its
// arguments itself; for four flags that is a short loop.
func parseArgs(args []string) (config, error) {
	cfg := config{color: "auto"}
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			// Everything after -- is a pattern or file, even if it
			// starts with '-'.
			positional = append(positional, args[i+1:]...)
			i = len(args)

		case strings.HasPrefix(arg, "--"):
			if err := cfg.setLong(arg[2:]); err != nil {
				return cfg, err
			}

		case len(arg) > 1 && arg[0] == '-':
			// One or more short flags: -i, -n, -in. A lone "-" is not a
			// flag: it is the file name for standard input.
			for _, c := range arg[1:] {
				if err := cfg.setShort(c); err != nil {
					return cfg, err
				}
			}

		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) == 0 {
		return cfg, errors.New("missing PATTERN")
	}
	cfg.pattern = positional[0]
	cfg.files = positional[1:]
	return cfg, nil
}

func (cfg *config) setShort(c rune) error {
	switch c {
	case 'i':
		cfg.ignoreCase = true
	case 'n':
		cfg.lineNumber = true
	case 'v':
		cfg.invert = true
	case 'h':
		return errHelp
	default:
		return fmt.Errorf("unknown flag -%c", c)
	}
	return nil
}

// setLong handles a long flag, given without its leading "--", such as
// "line-number" or "color=never".
func (cfg *config) setLong(flag string) error {
	name, value, hasValue := strings.Cut(flag, "=")
	if name == "color" || name == "colour" {
		if !hasValue {
			value = "always"
		}
		switch value {
		case "auto", "always", "never":
			cfg.color = value
			return nil
		}
		return fmt.Errorf("invalid --%s value %q: want auto, always or never", name, value)
	}

	if hasValue {
		return fmt.Errorf("flag --%s takes no value", name)
	}
	switch name {
	case "ignore-case":
		cfg.ignoreCase = true
	case "line-number":
		cfg.lineNumber = true
	case "invert-match":
		cfg.invert = true
	case "help":
		return errHelp
	default:
		return fmt.Errorf("unknown flag --%s", name)
	}
	return nil
}
