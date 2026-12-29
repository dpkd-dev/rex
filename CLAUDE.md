# rex

A regex engine and grep-like CLI written in Go from scratch. This is a learning project: the
user is building it to understand how regex engines work, so the explanation matters as much
as the code.

Module: `github.com/dpkd-dev/rex` (Go 1.27)

## Layout

- `internal/regex/`: the regex engine (parsing, compiling, matching). No I/O, no flags, no CLI concerns.
- `cmd/rex/`: the grep-like CLI. Reads files or stdin, calls into `internal/regex`, prints matches.

Keep the engine independent of the CLI. If the CLI needs something from the engine, add it to
the engine's API; don't reach into the engine's internals from `cmd/`.

## Rules

1. **Standard library only.** No third-party modules. `go.mod` must have no `require` lines.
2. **Never use Go's `regexp` package in non-test code.** It is allowed only in `_test.go`
   files, as a reference implementation to compare results against. Check before finishing:
   `grep -rn '"regexp"' --include='*.go' . | grep -v '_test.go'` must print nothing.
3. **Table-driven tests for every feature.** Each feature (a new operator, a character class,
   a CLI flag, etc.) gets a table of cases: a slice of structs with a `name` field, looped with
   `t.Run(tc.name, ...)`. Include edge cases: empty pattern, empty input, no match, match at
   start and end, and invalid patterns that should return an error.
4. **Compare against `regexp` where the semantics are the same.** For features where rex
   should match Go's `regexp` behaviour, add test cases that run both and compare results.
   Where rex deliberately behaves differently, say so in a comment on the test case.
5. **Verify before calling work done.** Run both and make sure they pass:
   ```
   go test ./...
   go vet ./...
   ```
   Also run `gofmt -l .` and fix anything it lists. If a check fails, report the failure; don't
   say the work is finished.

## Explain design choices

The user wants to learn, so with each change:

- Say **what** you chose and **why**, and name the alternatives you rejected. For example:
  backtracking vs. Thompson NFA vs. DFA, recursive descent vs. precedence climbing,
  representing character classes as ranges vs. bitsets.
- Point out trade-offs in performance, complexity, and correctness, such as exponential
  backtracking on patterns like `(a*)*b`.
- Keep the explanation in your reply, and put short comments in the code where the reasoning
  isn't obvious from reading it. Don't write essays in comments.
- Prefer small, incremental steps the user can follow over large drops of code. Build one
  feature at a time, with its tests, before moving to the next.
- When a concept has a well-known reference (Thompson's 1968 paper, Russ Cox's regex articles),
  mention it so the user can read further.

## Commands

```
go build ./...                    # build everything
go run ./cmd/rex PATTERN [FILE...] # run the CLI
go test ./...                     # run all tests
go test -run TestName ./internal/regex  # run one test
go vet ./...                      # static checks
gofmt -l .                        # list unformatted files
```
