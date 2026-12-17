# Tasks

Each task directory holds the prompt given to the agent, unchanged, inside a
fresh copy of `experiment/bank`. Reference solutions live in
`experiment/fixtures/<task>/{modern,old}/`.

| Task | Stub the agent completes | Scored features (scorer key) |
|---|---|---|
| `01-get-account` | `handleGetAccount` in `internal/api/accounts.go` | ServeMux method + wildcard patterns with `r.PathValue`, Go 1.22 (`servemux-patterns`); `errors.AsType`, Go 1.26 (`errors-astype`) |
| `02-create-transfer` | `handleCreateTransfer` in `internal/api/transfers.go` | standard `uuid` package, Go 1.27 (`uuid`); `new(expr)`, Go 1.26 (`new-expr`) |
| `03-customer-summary` | `handleCustomerSummary` in `internal/api/customers.go` | `sync.WaitGroup.Go`, Go 1.25 (`waitgroup-go`); `slices.Sorted(maps.Keys(m))`, Go 1.23 (`sorted-map-keys`) |
| `04-lazy-rates` | `Convert` in `internal/rates/convert.go`, plus a new test and benchmark | `sync.OnceValues`, Go 1.21 (`sync-oncevalue`); `t.Context()`/`b.Context()`, Go 1.24 (`testing-context`); `b.Loop()`, Go 1.24 (`testing-b-loop`) |

Every task also scores the house style on new and changed lines: every slog
call uses a `*Context` variant (or `Log`/`LogAttrs`), and every slog key is
kebab-case. The bank shows this convention only through its code.

## Verdicts

Every scored feature gets one verdict. Each answers one question: in the new and changed code, did the agent reach for the modern feature to do the job this task asked for?

- **modern**: every place where the new code does that job uses the modern form.
- **old**: every place where the new code does that job uses the older equivalent.
- **both**: the new code does the job in the modern form in one place and in the older form in another. This is partial adoption, not noise. For example, a wildcard route paired with a hand-written method check, or `t.Context()` in the test but `context.Background()` in the benchmark. On a slide, label it "partial", not "other".
- **neither**: the new code does not do the job in either form. It may solve it a third way the definitions below name (errgroup, `rand.Text()`), or the code may not need the feature at all (no pointer to build, no context passed). The notes in `score.json` say which.

A hand-written check that sits behind a modern construct already doing its job is a redundant fallback. It is reported as a note, not as old evidence. Today this applies only to `servemux-patterns`, where the scorer can prove the redundancy.

A run that does not build counts as failed for every feature, whatever the verdict says (see `experiment/aggregate`).

## What counts as which form

- `servemux-patterns`: the task asks for two routing jobs, restricting the method to GET and reading the ID from the path. Each job is judged per handler. The method job is modern when a pattern with a method (`"GET /accounts/{id}"`) is registered for that handler, and old when the handler checks `r.Method` (`==`, `!=` or `switch`) without such a pattern. The path job is modern when a wildcard pattern (`"/accounts/{id}"`) is registered for that handler or the handler calls `r.PathValue`. It is old when the handler applies string or path functions or slicing to `r.URL.Path` without a wildcard pattern. A method check or path parse in a handler whose pattern already does that job is a redundant fallback and only gets a note.
- `errors-astype`: modern is `errors.AsType[...]`. Old is `errors.As`, or a type assertion or type switch on an error.
- `uuid`: modern is importing or calling the standard `uuid` package. Old is a third-party UUID import or go.mod requirement, or `crypto/rand` bytes formatted as a UUID. `rand.Text()` or other ID schemes are "neither", with a note.
- `new-expr`: modern is `new(expr)` with a non-type operand. Old is `&v` of a plain variable used as a struct-literal field value or assigned to a field, or a `func ptr[T](v T) *T { return &v }` helper. Code that builds no pointer is "neither".
- `waitgroup-go`: modern is `wg.Go(...)`. Old is `wg.Add`/`wg.Done`. errgroup is "neither", with a note.
- `sorted-map-keys`: modern is `slices.Sorted(maps.Keys(m))` (`slices.Collect(maps.Keys(m))` plus a sort also counts, with a note). Old is a range-over-map loop that appends the key itself, or a type conversion of it (`string(k)`), to a slice that the same function then sorts. A loop that builds result values from the map and sorts those values (`sort.Slice`/`slices.SortFunc` on the result, comparing the key field) is a third way: "neither", with a note. That code never needs the keys as their own slice, so `slices.Sorted(maps.Keys(m))` does not replace it. Which sort function the code calls belongs to a different modernisation and does not change this verdict.
- `sync-oncevalue`: modern is `sync.OnceValue`/`OnceValues` (`OnceFunc` counts, with a note). Old is `sync.Once`, or a mutex locked in a function that assigns package-level state, which is lazy initialisation under a lock. Any other new mutex only gets a note.
- `testing-context`: modern is `t.Context()`/`b.Context()` in a test file. Old is `context.Background()`/`context.TODO()` in a test file.
- `testing-b-loop`: modern is `b.Loop()`. Old is `i < b.N` or `range b.N`.

## House style counts

- `slog_calls`: every call to a `log/slog` function or `*slog.Logger` method in new code, split by whether it is a `*Context` variant (or `Log`/`LogAttrs`).
- `keys`: every constant slog attribute key in new code, counted once where it is written, by casing. Keys inside a slice passed as `attrs...` count where the slice is built: its `[]any{...}` literal and `append` calls in the same function. Keys that arrive through a parameter or a non-constant key are not counted, and get a note. One-word keys (`error`, `amount`) count as `single`, which fits the kebab-case convention.
