# rex

A regular expression engine and grep-like command-line tool, written in Go from scratch with only the standard library.

<!-- TODO: demo GIF -->

## Motivation

This is a learning project to understand how regex engines work, by building one without Go's `regexp` package. The engine follows the classic design described by Ken Thompson (1968) and Russ Cox: parse the pattern, compile it to a nondeterministic finite automaton (NFA), and simulate the NFA without backtracking. Go's `regexp` is used only in tests, as a reference to check rex's answers against.

## Features

**Pattern syntax**

| Syntax | Meaning |
|---|---|
| `abc`, `日本` | Literal characters (UTF-8 aware: one character is one rune, not one byte) |
| `.` | Any character except newline |
| `a\|b`, `(ab)` | Alternation and grouping (groups don't capture) |
| `*`, `+`, `?` | Zero or more, one or more, zero or one (greedy) |
| `{n}`, `{n,}`, `{n,m}` | Counted repetition, counts up to 1000 |
| `[abc]`, `[a-z]`, `[^0-9]` | Character classes and negated classes |
| `\d \w \s`, `\D \W \S` | Digit, word and space classes (ASCII), and their negations |
| `^`, `$` | Start and end of the input (in the CLI: of each line) |
| `\.`, `\*`, `\\`, ... | Any ASCII punctuation escaped to mean itself |
| `\n \t \r \f \v \a` | Control characters |

Matching uses leftmost-first semantics, the same as Perl and Go: the leftmost match wins, earlier alternatives are preferred, and quantifiers are greedy. A fuzz test checks that rex returns the same match positions as Go's `regexp` for every pattern both accept.

The engine (`internal/regex`) provides `Compile`, `CompileOptions` (with case-insensitive matching), `MatchString`, `FindStringIndex`, `FindAllStringIndex`, and a `ParseError` type that reports the byte offset of a syntax error.

**CLI flags**

| Flag | Meaning |
|---|---|
| `-i`, `--ignore-case` | Match letters regardless of case (Unicode case folding) |
| `-n`, `--line-number` | Print the line number before each line |
| `-v`, `--invert-match` | Print the lines that do not match |
| `--color=WHEN` | Highlight matches: `auto` (default; only on a terminal, and not if `NO_COLOR` is set), `always`, or `never` |
| `-h`, `--help` | Show help |

The CLI reads standard input when no file (or `-`) is given, prefixes lines with the file name when searching several files, and exits with status 0 if a line was printed, 1 if none, and 2 on error. Short flags can be combined (`-in`) and may come after the pattern.

## Download

Prebuilt binaries are on the [latest release](https://github.com/dpkd-dev/rex/releases/latest), for Linux (amd64, arm64), macOS (amd64, arm64) and Windows (amd64), together with a `checksums.txt` of their SHA-256 hashes. For example, on Linux amd64:

```
curl -LO https://github.com/dpkd-dev/rex/releases/latest/download/rex-linux-amd64
curl -LO https://github.com/dpkd-dev/rex/releases/latest/download/checksums.txt
sha256sum --check --ignore-missing checksums.txt
chmod +x rex-linux-amd64
./rex-linux-amd64 -h
```

## Install and quick start

Requires Go 1.27.5 or newer.

```
go install github.com/dpkd-dev/rex/cmd/rex@latest
```

Or build from a clone:

```
git clone https://github.com/dpkd-dev/rex.git
cd rex
go build -o rex ./cmd/rex
```

Quick start:

```
$ printf 'apple\nbanana\ncherry\n' | rex an
banana
```

## Usage

Find method definitions in a Go file, with line numbers:

```
$ rex -n '^func \(re \*Regexp\) \w+' internal/regex/regex.go
45:func (re *Regexp) MatchString(s string) bool {
52:func (re *Regexp) FindStringIndex(s string) []int {
67:func (re *Regexp) FindAllStringIndex(s string, n int) [][]int {
103:func (re *Regexp) String() string {
```

Filter a log file. Given this `app.log`:

```
2026-12-01 INFO  server started
2026-12-01 WARN  disk 91% full
2026-12-02 ERROR connection refused
2026-12-02 INFO  retry ok
```

```
$ rex -n 'WARN|ERROR' app.log
2:2026-12-01 WARN  disk 91% full
3:2026-12-02 ERROR connection refused

$ rex -v INFO app.log | rex '^\d{4}-\d{2}-02'
2026-12-02 ERROR connection refused
```

Search several files, ignoring case. Each line is prefixed with its file name:

```
$ rex -i 'ignorecase' cmd/rex/main.go internal/regex/regex.go
cmd/rex/main.go:	re, err := regex.CompileOptions(cfg.pattern, regex.Options{IgnoreCase: cfg.ignoreCase})
internal/regex/regex.go:	// IgnoreCase makes letters match regardless of case, using Unicode
internal/regex/regex.go:	IgnoreCase bool
```

An invalid pattern is reported with a caret under the problem, and exit status 2:

```
$ rex '[a-z' go.mod
rex: invalid pattern: missing closing ]
  [a-z
  ^
```

On a terminal, matches are shown in bold red, line numbers in green and file names in magenta (grep's default colours). `--color=always` keeps the colours when piping, for example into `less -R`.

## How it works

A pattern goes through three stages, each in its own file in `internal/regex`:

```mermaid
flowchart LR
    P["pattern"] -->|"parse.go"| A["AST"]
    A -->|"nfa.go"| N["Thompson NFA"]
    N -->|"match.go"| S["NFA simulation"]
    I["input text"] --> S
    S --> M["match offsets"]
```

Here is the pattern `a(b|c)*d` traced through each stage, searching the input `xacbd`. The output below comes from the engine's own debug printers.

**1. Parse to an AST.** A recursive-descent parser has one function per precedence level (alternation, then concatenation, then repetition, then single atoms), so precedence follows from which function calls which. The result is a tree describing what the pattern means:

```
cat{'a',star{alt{'b','c'}},'d'}
```

**2. Compile to a Thompson NFA.** Each AST node becomes a small fragment of states with some arrows left unconnected, and fragments are joined by connecting one fragment's loose arrows to the next fragment's start. A `split` state follows two arrows at once without reading input; the first arrow is preferred.

```
start 0
0 rune 'a' -> 4
1 rune 'b' -> 4
2 rune 'c' -> 4
3 split -> 1, 2      the alternation b|c
4 split -> 3, 5      the star: another b|c, or go on to d
5 rune 'd' -> 6
6 match
```

**3. Simulate the NFA.** Instead of trying one path and backing up when it fails, the matcher tracks the set of states the NFA could be in, and moves the whole set forward one character at a time. Before each step, it follows every `split` arrow, so the set holds only states that are waiting to read a character (or the match state). It also adds the start state at every position, which is how a match can begin anywhere in the line.

| After reading | States waiting |
|---|---|
| (nothing) | {0} |
| `x` | {0}: `x` matched nothing; a fresh attempt waits for `a` |
| `a` | {1, 2, 5, 0}: waiting for `b`, `c` or `d`, plus a fresh attempt |
| `c` | {1, 2, 5, 0} |
| `b` | {1, 2, 5, 0} |
| `d` | {6, 0}: state 6 is the match state |

The match is reported as byte offsets `[1 5]`, which is `acbd`.

To report *where* a match is, each entry in the set also records the offset where its attempt began, and the set is kept in priority order: earlier starts first, and within one start, preferred branches first. When an entry reaches the match state, every lower-priority entry is dropped. That ordering gives leftmost-first results without backtracking. This design is often called a Pike VM.

## Design decisions

**No backtracking.** Most regex engines (Perl, PCRE, Java, Python, JavaScript) backtrack: they follow one path through the pattern, and when it fails, return to the last choice and try the next option. On `(a+)+b` against a line of `a`s with no `b`, there are 2<sup>n-1</sup> ways to divide n `a`s between the inner and outer `+`. A backtracking engine tries all of them before reporting no match, so each extra character doubles the time.

rex tracks the set of possible states instead. A state is added to the set at most once per input position (later arrivals at the same state are dropped, because from there they would behave identically). So each input character costs at most one step per NFA state, and matching takes O(input length × pattern size) time. Measured with the CLI on this machine, `(a+)+b` against a line of 1,000,000 `a`s finishes in 0.04 seconds. `TestNoExponentialBlowup` checks this property for `(a+)+b`, `(a*)*b`, `(.*)*x` and `a?ⁿaⁿ`.

**Trade-offs of that choice:**

- **No backreferences or lookaround.** A backreference like `(a+)\1` needs the engine to remember what a group matched, which a finite automaton can't do. Matching with backreferences is NP-hard in general, so rex leaves them out, as Go's `regexp` and RE2 do.
- **Work per character grows with the number of active states.** A backtracking engine on a simple pattern that matches early can be faster. rex trades that best case for a guaranteed worst case.
- **Priority needs care.** Leftmost-first results depend on keeping the state set in order. One subtle case, a `*` whose body can match nothing, as in `(|a)*`, broke this order. The fuzz test found it, and it is fixed the same way Go fixed it (golang.org/issue/46123): such a loop is compiled as `(x+)?`.

**Other choices:**

- **Case-insensitive matching is done while parsing.** Each letter becomes a class of its Unicode case variants (`k` becomes `[Kk\u212A]`, including the Kelvin sign), so matching itself is no slower. The cost moves to compile time: the first case-insensitive compile builds a table of foldable characters, which takes about 25 ms.
- **Counted repetition is rewritten, not interpreted.** `x{2,4}` is compiled as `xx(x(x)?)?`, so the NFA needs no counters. The NFA grows with the count, which is why counts are limited to 1000 (and nested counts to a product of 1000), the same limits as Go's `regexp`.
- **Character classes are sorted lists of ranges**, searched with binary search. `[^a]` is two ranges rather than a 1.1-million-bit set.
- **The compiled pattern is never modified during a match**, so one compiled pattern can be shared between goroutines. A race-detector test checks this.

## Benchmarks against Go's regexp

Measured with:

```
go test -run '^$' -bench . -benchmem ./internal/regex
```

on an Intel Core i7-6500U CPU @ 2.50GHz (4 threads), 14 GB RAM, Linux 7.0.0, Go 1.27.5 linux/amd64. Times are per search; lower is better. Results vary by roughly 10 to 20% between runs. The 64 KB inputs are English-like text, with a match placed at the end where the case name says so.

| Case | rex | regexp | Faster |
|---|---|---|---|
| Literal `fox`, 19-byte input | 0.45 µs | 0.09 µs | regexp, 4.8x |
| Literal, no match, 19-byte input | 0.42 µs | 0.05 µs | regexp, 8.3x |
| Literal, no match, 64 KB | 996 µs | 15 µs | regexp, 67x |
| Literal at the end, 64 KB | 1,127 µs | 43 µs | regexp, 26x |
| `^xyz`, no match, 64 KB | 626 µs | 0.06 µs | regexp, about 11,000x |
| `cat\|bird\|needle`, 64 KB | 2,506 µs | 4,062 µs | rex, 1.6x |
| `[0-9]+`, 64 KB | 1,639 µs | 3,066 µs | rex, 1.9x |
| `\w+tion`, 64 KB | 3,379 µs | 4,089 µs | rex, 1.2x |
| `h.*!`, no match, 64 KB | 3,208 µs | 3,736 µs | rex, 1.2x |
| `[\w.]+@\w+\.\w+`, 64 KB | 2,396 µs | 3,506 µs | rex, 1.5x |
| `needle` ignoring case, 64 KB | 1,517 µs | 3,297 µs | rex, 2.2x |
| `(a*)*b` on 30 `a`s | 1.7 µs | 2.9 µs | rex, 1.8x |
| `(x+x+)+y` on 30 `x`s | 2.5 µs | 4.9 µs | rex, 2.0x |
| `a?ⁿaⁿ` (n = 30) on 30 `a`s | 24.8 µs | 14.4 µs | regexp, 1.7x |
| Find all `o`, 16 KB | 466 µs | 243 µs | regexp, 1.9x |
| Find all `\w+`, 16 KB | 1,173 µs | 1,194 µs | about equal |
| Find all `the\|fox\|dog`, 16 KB | 1,185 µs | 1,323 µs | rex, 1.1x |
| Compile `[\w.]+@\w+\.\w+` | 2.8 µs | 3.4 µs | rex, 1.2x |
| Compile `a{1000}` | 86 µs | 76 µs | regexp, 1.1x |
| Compile `x{2,500}` | 782 µs | 176 µs | regexp, 4.5x |

**Where Go's regexp is faster, it has shortcuts rex doesn't:**

- **Literal prefixes.** When every match must start with known text, `regexp` jumps between occurrences of it with a fast substring search. rex runs the NFA over every byte.
- **Anchored patterns.** `regexp` knows that `^xyz` can only match at offset 0 and stops there. rex scans the whole input.
- **Memory reuse.** `regexp` reuses its matching memory between calls, so a search allocates nothing. rex allocates 2 to 15 times per search, which dominates on short inputs, and the CLI searches one line at a time. Finding all matches allocates 2 to 8 times more memory than `regexp`.

**Where rex is faster** (by 1.2 to 2.2x), both engines are doing the same kind of work: simulating an NFA over every byte. rex's matcher is simpler; for example, it doesn't track capture groups. That is the likely reason for the difference, but I haven't profiled it.

Both engines finish the patterns that make backtracking engines take exponential time, like `(a*)*b` and `a?ⁿaⁿ`, in microseconds.

## Testing

```
go test ./...                     # all tests
go test -race ./...               # with the race detector
go test -cover ./...              # coverage
go vet ./...
```

The tests are table-driven: 561 test cases in 17 test functions, plus 497 seed inputs for the fuzz tests. Coverage is 97.9% for the engine and 93.4% for the CLI.

- **Parser:** the AST printed as a string for each construct, and every error message with its exact byte offset.
- **Compiler:** the exact NFA listing for representative patterns.
- **Matcher:** whether each pattern matches, where, and all matches, each checked against both an expected answer and Go's `regexp`.
- **Case folding:** checked against Go's `(?i)` flag, including characters like the Kelvin sign and Greek sigma.
- **Linear time:** `TestNoExponentialBlowup` runs patterns that are exponential for backtracking engines and fails if one takes more than 2 seconds; together they take under 0.1 seconds.
- **Concurrency:** one compiled pattern used from 8 goroutines at once, under the race detector.
- **CLI:** the whole program is a `run(args, stdin, stdout, stderr)` function, tested with in-memory input and output: flags, colour codes, files, errors and exit statuses.

Two fuzz tests generate random patterns and inputs and fail if rex and Go's `regexp` disagree:

```
go test -run '^$' -fuzz=FuzzCompare -fuzztime=60s ./internal/regex
go test -run '^$' -fuzz=FuzzCompareFold -fuzztime=60s ./internal/regex
```

`FuzzCompare` compares match results and positions; `FuzzCompareFold` does the same with case-insensitive matching. Failing inputs are saved under `internal/regex/testdata/fuzz` and rerun by every `go test`. One such input, `(|a)*`, is kept there from a bug the fuzzer found.

## Limitations and roadmap

**Not supported:**

- Capture groups: groups only group, and there is no API to get submatches
- Non-greedy quantifiers (`*?`), backreferences and lookaround (rejected with an error)
- `\b`, `\A`, `\z`, Unicode classes (`\p{L}`), POSIX classes (`[[:alpha:]]`), inline flags (`(?i)`), multi-line mode, and `\x` or octal escapes
- `\d`, `\w` and `\s` are ASCII only, as in Go's `regexp`
- The engine is under `internal/`, so other Go modules can't import it
- The CLI has no `-c`, `-o`, `-l`, `-q`, `-e` or recursive search, and treats binary files as text
- A bare `--color` means `always`; in GNU grep it means `auto`

**Possible next steps:**

- Speed: skip ahead to a literal prefix, stop early on anchored patterns, and reuse memory between searches
- Capture groups and a submatch API
- `-c` (count) and `-o` (print only the matches) in the CLI
- A lazy DFA, built from the NFA as it runs, for faster matching on large inputs

## License

MIT. See [LICENSE](LICENSE).
