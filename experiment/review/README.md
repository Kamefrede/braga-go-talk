# Linter versus AI reviewer on one house rule

The rule is "slog keys are kebab-case". It is enforced two ways on the same three diffs:

- **Linter:** sloglint with `key-naming-case: kebab`.
- **AI reviewer:** the Pi coding agent with Kimi K3.1 Pro through OpenRouter, given `prompt.md`.

## Files

| Path | What |
|---|---|
| `base/` | Small payments module (`payments/service.go`, 112 lines) that every diff applies to |
| `gen/gen.py` + `gen/*.tmpl` | Builds the diffs. A template line ending in `//!V:<key>` is a planted violation. The generator strips the marker and records the line |
| `diffs/{small,medium,large}.diff` | 38, 190 and 586 changed lines, with 2, 5 and 9 violations. Each applies with `patch -p1` and passes `go vet` |
| `diffs/answers.json` | file:line, key, kind and case of each violation. The constant-key violation also accepts its definition line and constant name |
| `prompt.md` | The rule as a reviewer instruction |
| `linter.sh` | Linter side (run) |
| `ai.sh` | AI side (written, dry-run only) |
| `score.py` | Scoring, Pi JSONL parsing and the report. `test_score.py` tests it against `samples/` |
| `results/`, `results-deepseek/`, `results-kimi/` | Per-run records (`ai-*.json`, the gzipped Pi stream `ai-*.jsonl.gz`, any non-empty stderr), `results.json` and `results.md` |

The violation mix across the large diff: 2 camelCase key-value keys, 1 snake_case key-value key, 3 attributes (`slog.String`, `slog.Int64`, `slog.Any`), 1 named constant, 1 `logger.With` key and 1 `slog.Group` name. Bait for false positives includes snake_case values (`"pending_review"`, `"manual_review"`, `"missing_locally"`) and `json:"payment_id"` struct tags.

## Scoring

A finding matches a violation when it names the same file and either sits within 2 lines of it or names the same key. Each violation matches once. A repeat finding is a duplicate, not a false positive. Linter findings count only when their text mentions kebab-case.

## Linter results (run 2026-12-16, golangci-lint v2.16.0)

| Diff | Caught | False positives | Warm median of 10 | First run, cold cache |
|---|---:|---:|---:|---:|
| small (38 lines) | 2/2 | 0 | 0.60 s | 0.45 s |
| medium (190 lines) | 5/5 | 0 | 0.36 s | 0.42 s |
| large (586 lines) | 9/9 | 0 | 0.44 s | 0.49 s |

At this size, run time is mostly startup, so the small/medium/large order is noise. Raw times are in `results/linter-*.json`.

Three things to know before claiming "one config line":

1. **golangci-lint's output limits hide findings.** With only the one sloglint line, the default `max-same-issues: 3` shows 3 of 5 on medium and 3 of 9 on large. All nine need `issues.max-same-issues: 0` as well.
2. **sloglint's `no-mixed-args` is on by default in golangci-lint.** It also reports 1 base-file call that mixes key-value pairs and attributes. That is a different rule, so it is excluded from the score.
3. **Constant keys are checked only when defined in the same file** (probe in `results/probe-constants.txt`). sloglint flagged a same-file constant and a literal. It missed a constant from another file of the same package, a constant from another package, and an other-package constant inside `slog.Int(…)`. The diffs use a same-file constant, so the linter caught it.

sloglint did check keys in `logger.With(…)` and the `slog.Group` name.

## Running the AI side

```bash
export OPENROUTER_API_KEY=…
./ai.sh            # 10 runs per diff, 30 runs in total
./ai.sh -n 3 small # a quick check first
```

Each run uses a fresh temp copy of `base/` with the diff applied. Pi gets `@prompt.md @change.diff` and read-only tools (`read,grep,find,ls`), with no session, no context files, extensions, skills or MCP. `./ai.sh --dry-run` prints the exact command for every run. At the end, `ai.sh` calls `score.py report results`, which writes `results.json` and `results.md` with both reviewers side by side.

**Estimated cost:** USD 0.50 to 2.50 for the default 30 runs. Kimi K3.1 Pro costs USD 0.21 per million input tokens and 8.10 per million output tokens on OpenRouter (fetched 2026-12-16). The estimate assumes 10k to 40k input tokens and 2k to 8k output tokens per run. It has not been measured.

Not verified: ai.sh has never called Pi for real. The JSONL parsing follows Pi 1.8.0's docs (`docs/json.md`) and the `Usage` type in pi-ai, tested on a hand-written sample only. There is no per-run timeout.
