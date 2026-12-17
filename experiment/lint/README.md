# Lint setup for "Your AI writes Go like it's 2022"

The golangci-lint v2 setup the talk argues for. It flags the old form of nine modern Go idioms, plus two slog house-style rules.

## Install into a project

Copy three things to the project root, then run `golangci-lint run ./...` with no flags:

- `.golangci.yml`
- `go.work`
- `gorules/` (with its `go.mod` and `go.sum`)

Do not copy `testdata/`. When the project already has a `go.work`, add `./gorules` to its `use` list instead of copying ours.

Why `go.work`: ruleguard type-checks the rules file by running `go list` from the current directory, so `github.com/quasilyte/go-ruleguard/dsl` must be in the build list. Without it, golangci-lint stops with `could not import github.com/quasilyte/go-ruleguard/dsl` (measured). The workspace adds `gorules/` as a second module that requires `dsl`. The project's own `go.mod` stays untouched. The other way is to add `require github.com/quasilyte/go-ruleguard/dsl v0.3.23` to the project's `go.mod`.

`failOn: all` makes a broken rules file fail the whole run. Without it, ruleguard silently runs with no rules.

Tested with golangci-lint v2.16.0 and Go 1.27.5. Older versions were not tested.

## Coverage, as verified on `testdata/`

| # | Old form | Caught by | Kind |
|---|---|---|---|
| 1 | `r.Method` check or `switch r.Method`, plus `strings.TrimPrefix/CutPrefix/Split(r.URL.Path, …)` | ruleguard `manualRouting` (`gorules/modern.go`) | custom rule, approximation (see false positives) |
| 2 | `sync.Once` + package vars | ruleguard `onceDo` (any `.Do` on `sync.Once`) | custom rule. forbidigo with `analyze-types: true` and `^sync\.Once\.Do$` bans the same calls by config (measured) |
| 3 | `for k := range m { s = append(s, k) }`, plain or named map type, sorted or not | ruleguard `mapKeys` (`gorules/mapkeys.go`, the on-stage rule) | custom rule |
| 4 | `wg.Add(1)` + `go func(){ defer wg.Done() }()` | modernize `waitgroupgo` and revive `use-waitgroup-go` | opt-in |
| 4 | `wg.Add(len(xs))` form | revive `use-waitgroup-go` only. It matches only a variable named `wg` | opt-in |
| 5 | `context.Background()` / `context.TODO()` in tests | usetesting (`context-background`, `context-todo`) | opt-in |
| 5 | `context.WithCancel(context.Background())` in tests | modernize `testingcontext` and usetesting | opt-in |
| 6 | `for i := 0; i < b.N; i++` and `for range b.N` | ruleguard `benchN` (any `b.N` on `*testing.B`) | custom rule. forbidigo with `analyze-types: true` and `^testing\.B\.N$` bans the same uses by config (measured). modernize's `bloop` is left out of its suite upstream |
| 7 | `var e *T; if errors.As(err, &e)` | modernize `errorsastype` (only an `if` condition with no init, target unused outside the `if`) | opt-in |
| 7 | `switch { case errors.As(err, &e): }` | ruleguard `errorsAsSwitch` | custom rule, one report per switch. Misses `errors.As(err, new(*T))` and `errors.As` inside `&&` or `\|\|` |
| 8 | `ptr[T]` helper returning `&v`, and its calls | modernize `newexpr` | opt-in |
| 8 | temp variable + `&v` (`l := limit; p.F = &l`) | ruleguard `tempAddr` | custom rule, one report per block. Misses `T{F: &l}` and `return &l` |
| 9 | `github.com/google/uuid`, `gofrs/uuid`, `satori/go.uuid` | depguard | opt-in, a ban |
| 9 | hand-rolled `fmt.Sprintf("%x-%x-%x-%x-%x", …)` | ruleguard `handRolledUUID` | custom rule, approximation: only that format string, with optional widths |
| style | `slog.Info` instead of `slog.InfoContext` | sloglint `context: all` | opt-in |
| style | non-kebab keys, including inside `slog.String(…)` | sloglint `key-naming-case: kebab` | opt-in |

"Opt-in" means the linter ships with golangci-lint but is off by default. golangci-lint's default set (errcheck, govet, ineffassign, staticcheck, unused) catches none of these.

`testdata/output.txt` holds the verified run (`testdata/run.sh`, which copies the setup into a temp copy of the fixture module): 24 findings, all in `old/`, and 0 in `modern/`. `modern/` also holds near-misses for the map-keys rule: a values loop, a filtered keys loop, a keys loop that also logs, and a slice-index loop. None fired.

## The on-stage rule (11 lines)

```go
//go:build ruleguard

package gorules

import "github.com/quasilyte/go-ruleguard/dsl"

func mapKeys(m dsl.Matcher) {
	m.Match(`for $k := range $m { $s = append($s, $k) }`).
		Where(m["m"].Type.Underlying().Is(`map[$_]$_`)).
		Report(`use slices.Collect(maps.Keys($m)), or slices.Sorted(maps.Keys($m))`)
}
```

The body pattern `{ $s = append($s, $k) }` matches only a body with exactly that one statement. So loops that append values or do other work do not match. `Underlying()` makes named map types (`type Balances map[string]int`) match too.

## Timings

Median of 5 runs each, `golangci-lint run ./...` with this config, Apple Silicon Mac. "Cold" clears golangci-lint's cache before each run. The Go build cache stays warm.

| Code | Go lines | Cold | Warm |
|---|---:|---:|---:|
| golangci-lint v2.16.0 source | 48,163 | 12.97 s | 1.82 s |
| `experiment/bank` | 1,027 | 1.60 s | 0.93 s |

Raw runs are in `timing-golangci-lint-src.txt` and `timing-bank.txt`. Reproduce them with `GOLANGCI_LINT=… ./timing.sh <project-dir>`.

## Findings on other code

- **`experiment/bank`** (as of this run, 1,027 lines): 1 finding. `internal/api/respond.go:12:53: any: interface{} can be replaced by any (modernize)`. Not edited. Either the bank's authors fix it, or they treat it as a planted old form.
- **golangci-lint source** (48k lines): 12 findings, all true positives. 6 `sync.Once.Do` (ruleguard). 6 from modernize's other analyzers: `rangeint`, `stringscut`, `slicesclip`, `stringsbuilder`.

## Known false positives and limits

- **Routing rule (#1).** It fires on any `r.Method` comparison, including legitimate ones in middleware (CORS preflight, method-override). The `r.URL.Path` rule fires in middleware that strips a prefix.
- **`sync.Once` rule (#2).** Every `once.Do` fires, including a `sync.Once` stored in a struct field for lazy setup. `sync.OnceFunc` can replace those too, but the rewrite is not always nicer.
- **`b.N` rule (#6).** It fires on every `b.N` use, including `b.ReportMetric(x/float64(b.N), …)`, which has no `b.Loop` equivalent.
- **UUID (#9).** depguard is a ban on three module paths, not an idiom check. The `Sprintf` rule only knows one format string. `hex.Encode` into a buffer with dashes is not caught.
- **`errors.As` in a switch (#7).** The pattern uses gogrep's internal spelling for a case clause wildcard (`gogrep_body`), which is undocumented and may break on a ruleguard upgrade.
- **Rules cache.** golangci-lint's cache does not notice a changed rules file. Run `golangci-lint cache clean` after editing `gorules/`.
- **Parallel runs.** The config sets `run.allow-parallel-runners`, because two golangci-lint processes started at the same moment otherwise fail with `parallel golangci-lint is running`.
- **revive `use-waitgroup-go`** only matches a WaitGroup variable named `wg`.
- **usetesting's** default `os-create-temp`, `os-mkdir-temp` and `os-setenv` checks are switched off to keep findings on topic. On the 48k-line run, `os-mkdir-temp` flagged `os.MkdirTemp(t.TempDir(), …)`, which already uses `t.TempDir()`.
- **modernize** runs its whole suite, so it also reports things outside the nine items (as it did on the golangci-lint source). That is intended.
- **Two golangci-lint defaults would hide findings**, so the config sets `uniq-by-line: false` and `max-same-issues: 0`.
