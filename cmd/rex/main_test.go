package main

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    config
		wantErr string // empty means no error
	}{
		{"pattern only", []string{"foo"}, config{color: "auto", pattern: "foo", files: []string{}}, ""},
		{"pattern and files", []string{"foo", "a", "b"}, config{color: "auto", pattern: "foo", files: []string{"a", "b"}}, ""},
		{"short flags", []string{"-i", "-n", "-v", "foo"}, config{ignoreCase: true, lineNumber: true, invert: true, color: "auto", pattern: "foo", files: []string{}}, ""},
		{"combined short flags", []string{"-inv", "foo"}, config{ignoreCase: true, lineNumber: true, invert: true, color: "auto", pattern: "foo", files: []string{}}, ""},
		{"long flags", []string{"--ignore-case", "--line-number", "--invert-match", "foo"}, config{ignoreCase: true, lineNumber: true, invert: true, color: "auto", pattern: "foo", files: []string{}}, ""},
		{"flag after pattern", []string{"foo", "-n", "a"}, config{lineNumber: true, color: "auto", pattern: "foo", files: []string{"a"}}, ""},
		{"color never", []string{"--color=never", "foo"}, config{color: "never", pattern: "foo", files: []string{}}, ""},
		{"bare color means always", []string{"--color", "foo"}, config{color: "always", pattern: "foo", files: []string{}}, ""},
		{"British spelling", []string{"--colour=always", "foo"}, config{color: "always", pattern: "foo", files: []string{}}, ""},
		{"double dash allows a dash pattern", []string{"-n", "--", "-x", "-n"}, config{lineNumber: true, color: "auto", pattern: "-x", files: []string{"-n"}}, ""},
		{"lone dash is a file", []string{"foo", "-"}, config{color: "auto", pattern: "foo", files: []string{"-"}}, ""},

		{"no arguments", nil, config{}, "missing PATTERN"},
		{"flags but no pattern", []string{"-n"}, config{}, "missing PATTERN"},
		{"unknown short flag", []string{"-x", "foo"}, config{}, "unknown flag -x"},
		{"unknown flag in a group", []string{"-nq", "foo"}, config{}, "unknown flag -q"},
		{"unknown long flag", []string{"--count", "foo"}, config{}, "unknown flag --count"},
		{"bad color value", []string{"--color=sometimes", "foo"}, config{}, `invalid --color value "sometimes": want auto, always or never`},
		{"value on a flag without one", []string{"--line-number=yes", "foo"}, config{}, "flag --line-number takes no value"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseArgs(tc.args)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("parseArgs(%q) error = %v, want %q", tc.args, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs(%q) error = %v", tc.args, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("parseArgs(%q) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}

// Short names for the colour codes, to keep the expected outputs readable.
const (
	red   = colorMatch
	mag   = colorFile
	green = colorLine
	cyan  = colorSep
	reset = colorReset
)

func TestRun(t *testing.T) {
	// Files that tests can name. Each test runs in a fresh temporary
	// directory holding these.
	files := map[string]string{
		"a.txt":    "apple\nbanana\ncherry\n",
		"b.txt":    "avocado\nblueberry\n",
		"noeol":    "first\nlast line, no newline",
		"long.txt": strings.Repeat("x", 100_000) + "needle\n",
	}

	tests := []struct {
		name     string
		args     []string
		stdin    string
		wantOut  string
		wantErr  string // stderr must contain this; empty means stderr is empty
		wantCode int
	}{
		// Basics
		{"matching lines from stdin", []string{"o"}, "foo\nbar\nboo\n", "foo\nboo\n", "", 0},
		{"no matching line", []string{"z"}, "foo\nbar\n", "", "", 1},
		{"empty input", []string{"a"}, "", "", "", 1},
		{"last line without newline", []string{"o"}, "foo", "foo\n", "", 0},
		{"empty line", []string{"^$"}, "a\n\nb\n", "\n", "", 0},
		{"regex features", []string{`^\d{3}-\d{4}$`}, "555-1234\n55-1234\n", "555-1234\n", "", 0},

		// Flags
		{"-n numbers lines", []string{"-n", "o"}, "foo\nbar\nboo\n", "1:foo\n3:boo\n", "", 0},
		{"-v inverts", []string{"-v", "o"}, "foo\nbar\nboo\n", "bar\n", "", 0},
		{"-v with every line matching", []string{"-v", "."}, "a\nb\n", "", "", 1},
		{"-v -n", []string{"-vn", "o"}, "foo\nbar\nboo\n", "2:bar\n", "", 0},
		{"-i ignores case", []string{"-i", "hello"}, "HELLO\nhelp\nHeLLo there\n", "HELLO\nHeLLo there\n", "", 0},
		{"without -i case matters", []string{"hello"}, "HELLO\n", "", "", 1},
		{"-i -v", []string{"-iv", "a"}, "A\nb\n", "b\n", "", 0},
		{"flag after pattern", []string{"o", "-n"}, "foo\n", "1:foo\n", "", 0},
		{"pattern starting with dash", []string{"--", "-x"}, "a-x\nax\n", "a-x\n", "", 0},

		// Colour
		{"color always", []string{"--color=always", "an"}, "banana\n", "b" + red + "an" + reset + red + "an" + reset + "a\n", "", 0},
		{"color with line numbers", []string{"--color=always", "-n", "b"}, "ab\n", green + "1" + reset + cyan + ":" + reset + "a" + red + "b" + reset + "\n", "", 0},
		{"color skips empty matches", []string{"--color=always", "x*"}, "ab\n", "ab\n", "", 0},
		{"color of a multi-byte match", []string{"--color=always", "é+"}, "café\n", "caf" + red + "é" + reset + "\n", "", 0},
		{"color with -i", []string{"--color=always", "-i", "a"}, "bA\n", "b" + red + "A" + reset + "\n", "", 0},
		{"color with -v has no matches to show", []string{"--color=always", "-v", "x"}, "abc\n", "abc\n", "", 0},
		{"color never", []string{"--color=never", "a"}, "a\n", "a\n", "", 0},
		{"color auto into a buffer is off", []string{"a"}, "a\n", "a\n", "", 0},

		// Files
		{"one file has no name prefix", []string{"an", "a.txt"}, "", "banana\n", "", 0},
		{"several files have name prefixes", []string{"b", "a.txt", "b.txt"}, "", "a.txt:banana\nb.txt:blueberry\n", "", 0},
		{"name and line number", []string{"-n", "rr", "a.txt", "b.txt"}, "", "a.txt:3:cherry\nb.txt:2:blueberry\n", "", 0},
		{"colored name", []string{"--color=always", "ch", "a.txt", "b.txt"}, "", mag + "a.txt" + reset + cyan + ":" + reset + red + "ch" + reset + "erry\n", "", 0},
		{"dash reads stdin", []string{"o", "-", "b.txt"}, "foo\n", "(standard input):foo\nb.txt:avocado\n", "", 0},
		{"file without final newline", []string{"last", "noeol"}, "", "last line, no newline\n", "", 0},
		{"line longer than 64KB", []string{"needle$", "long.txt"}, "", strings.Repeat("x", 100_000) + "needle\n", "", 0},

		// Errors: exit status 2, even if other files matched.
		{"missing file", []string{"a", "missing.txt"}, "", "", "rex: open missing.txt: no such file or directory", 2},
		{"missing file among others", []string{"an", "missing.txt", "a.txt"}, "", "a.txt:banana\n", "rex: open missing.txt: no such file or directory", 2},
		{"directory", []string{"a", "."}, "", "", "rex: read .: is a directory", 2},
		{"invalid pattern", []string{"ab(c"}, "", "", "rex: invalid pattern: missing closing )\n  ab(c\n    ^\n", 2},
		{"invalid pattern caret counts runes", []string{"日本("}, "", "", "  日本(\n    ^\n", 2},
		{"no pattern", nil, "", "", "rex: missing PATTERN\nRun 'rex -h' for help.\n", 2},
		{"unknown flag", []string{"-q", "a"}, "", "", "rex: unknown flag -q", 2},
		{"help", []string{"-h"}, "", usage, "", 0},
		{"long help", []string{"--help"}, "", usage, "", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range files {
				if err := os.WriteFile(dir+"/"+name, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir) // so the tests can use short, stable file names

			var stdout, stderr bytes.Buffer
			code := run(tc.args, strings.NewReader(tc.stdin), &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit status = %d, want %d", code, tc.wantCode)
			}
			if got := stdout.String(); got != tc.wantOut {
				t.Errorf("stdout = %q, want %q", got, tc.wantOut)
			}
			if tc.wantErr == "" && stderr.Len() > 0 {
				t.Errorf("stderr = %q, want nothing", stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.wantErr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tc.wantErr)
			}
		})
	}
}
