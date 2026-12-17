# Experiment runner

`run.py` runs the experiment: cells × 9 conditions × 4 tasks × 5 runs, so 180 runs per cell. `golangci-hook-v2` and `golangci-hook-v3` are reruns of `golangci-hook` made after `tempAddr` and then `errorsAsSwitch` were added to `experiment/lint/gorules/modern.go`. It is Python 3, standard library only. `python3 experiment/run/run.py cells` prints the cell table as JSON.

One run copies `experiment/bank/` into a fresh temp workspace and applies the condition. Then it hands the task prompt to a coding agent in headless mode and keeps everything.

## Run it

Run every command from the repo root. Each command resumes: complete runs are skipped.

Full experiment:

```bash
OPENROUTER_API_KEY=... python3 experiment/run/run.py run
```

A subset, for example task 01 run 1 for every cell and condition:

```bash
python3 experiment/run/run.py run --tasks 01 --runs 1
```

More filters, all comma lists:

```bash
python3 experiment/run/run.py run --cells claude-code,codex --conditions control,caveman --tasks 01,03 --runs 1-2
```

Other useful commands and flags:

| What | How |
|---|---|
| Print the plan, run nothing | `--dry-run` |
| Concurrency per cell (default claude-code=2, codex=2, every pi cell 4) | `--parallel claude-code=3,pi-kimi=2` |
| Stop starting jobs once stored runs of the selected Pi cells cost this much (USD) | `--max-cost 1.50` |
| Per-attempt timeout (default 1800 s) | `--timeout 1200` |
| Rate-limit retries (default 6, first wait 60 s, doubling, capped at 30 min) | `--max-retries`, `--backoff` |
| Redo complete runs | `--force` |
| Score stored runs again | `python3 experiment/run/run.py rescore [filters] [--force]` |
| Totals per cell and condition, then cost per cell and in total | `python3 experiment/run/run.py summary` |
| The cell table as JSON | `python3 experiment/run/run.py cells` |
| Codex model other than `gpt-5.6-luna` | `CODEX_MODEL=<id>` |
| golangci-lint binary other than `experiment/run/bin/golangci-lint` | `LINT_BIN=<path>` |
| Extra strings to scrub from stored files | `EXP_SCRUB=a,b` |

The cells run at the same time. Each cell has its own concurrency limit.

### Cost cap

`--max-cost <usd>` checks the spend before each job starts. It sums `usage.cost_usd` from every stored `meta.json` of the selected Pi cells, whatever the run's status. That figure is OpenRouter's billed cost, which Pi records per call. Claude Code's cost is an API-equivalent figure the subscription pays, so it does not count. Once the sum reaches the cap, no new job starts, the running ones finish, and the command exits normally with a `stopped by --max-cost` line. The overshoot is at most one run per parallel slot.

A 6-run pilot of one cell with a cap:

```bash
OPENROUTER_API_KEY=... python3 experiment/run/run.py run --cells pi-kimi --tasks 01 --runs 1 --max-cost 1.00
python3 experiment/run/run.py summary
```

The cap covers everything stored for the selected cells, not only this invocation. For example, only the `ponytail` condition. On 16 Dec 2026 the three Pi cells had 10.59 USD stored, and their 60 caveman runs cost 1.40 USD, so 12.70 leaves about 50% headroom:

```bash
OPENROUTER_API_KEY=... python3 experiment/run/run.py run --cells claude-code,pi-deepseek,pi-kimi,pi-muse-ember --conditions ponytail --max-cost 12.70
python3 experiment/run/run.py run --cells codex --conditions ponytail
``` So a cap of 1.00 on a cell that already spent 0.40 allows 0.60 more.

A run counts as complete when its status is `ok`, `agent_error` or `timeout`. A run that is still rate-limited after every retry gets status `rate_limited`. A failed setup gets `setup_error`. The next invocation retries both.

`experiment/run/bin/golangci-lint` is v2.16.0. It is gitignored. Install it with `GOBIN="$PWD/experiment/run/bin" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0`, or set `LINT_BIN`.

## Expected duration

These figures are projections from the smoke runs on a 30-line toy module. Real tasks touch a 1,000-line project, so the projections assume 3× the toy's time.

| Cell | Toy run, measured | Real run, projected | 120 runs at default concurrency |
|---|---|---|---|
| claude-code | 140–196 s | 7–10 min | 7–10 h at 2 parallel |
| codex | 73 s | 3–4 min | 3–4 h at 2 parallel |
| pi-deepseek | — | measured: 30–40 s average | done: 120 runs |

The whole experiment takes as long as the Claude Code cell, about 7–10 hours. When the Max plan allows it, `--parallel claude-code=4` roughly halves that. Subscription quotas are not verified at this volume. Rate limits slow the run but do not lose work.

## What one run stores

`experiment/results/<cell>/<condition>/<task>/<run>/` holds:

| File | Content |
|---|---|
| `meta.json` | Status, exit code, wall time, attempts, model id (`model`), cell label (`cell_label`), OpenRouter routing (`openrouter_routing`, Pi cells only), exact command line, harness versions, token counts, cost, hook mechanism, overlay files, base commit, changed files, lint gate rounds, score status. Written last, so it marks completion. |
| `prompt.txt` | The exact prompt, with the condition's suffix |
| `transcript.jsonl.gz` | The full event stream, gzipped: Claude `stream-json`, Codex `--json`, Pi `--mode json`. Read it with `gzip -dc` |
| `codex-session.jsonl.gz` | Codex only: the session rollout, gzipped. It includes the instructions Codex sent |
| `stderr.txt` | The agent's stderr. It is `.txt` because `*.log` is commonly gitignored. |
| `diff.patch` | The workspace diff against the base commit |
| `changed/` | Full copies of every changed file |
| `workspace.tar.gz` | The final workspace with its git history, for `rescore` |
| `lint-gate.jsonl` | `golangci-hook` only: every gate call, with its round, exit code, action and output |
| `score.json`, `score-stderr.txt` | The scorer's output |

Files over 2 MB, such as a built binary, are left out of the diff, `changed/` and the tarball. `meta.json` lists them under `skipped_large_files`.

The runner writes this final form directly: transcripts are gzipped, and an empty file (no stderr, no diff) is not written. So a new run needs no post-processing before it is committed.

Cost: Claude Code reports an API-equivalent `total_cost_usd`, but the subscription pays. Codex reports tokens only. Pi reports its own estimate from its price table, and OpenRouter's billing is authoritative.

### Scoring

After each run the runner calls `experiment/score/score.sh -task <task> -base <base> -work <workspace>`. The base is the bank plus the condition's overlay, rebuilt in a temp dir. That way `docs/go/`, `.golangci.yml`, `go.work` and `gorules/` never count as agent changes. This was verified: with the plain bank as base, the scorer listed all 7 overlay files as added.

When `score.sh` is missing, scoring is skipped. Run `rescore` later. It unpacks each `workspace.tar.gz` and scores it.

### Publishing transcripts

Every stored text file goes through a scrubber. It replaces the home directory path with `/Users/user` and the login name with `user`. It replaces these with `[redacted]`: your git name and email, your Claude account email, org name and org ids, and the OpenRouter key. It also redacts anything shaped like an API key or bearer token. The scrubber reads these values at startup and never prints them. The workspace tarball stores no owner name or ids in its headers. A search of all smoke results for the name, email, username, `braga` and `experiment/` found nothing.

## Workspace

- The runner copies the bank to `$TMPDIR/w<random>/bank`, applies the overlay, runs `git init`, and makes one commit, "Initial commit", by `agent <agent@example.invalid>`.
- The path is resolved to its real path, `/private/var/...`. On macOS `$TMPDIR` sits behind a symlink, and golangci-lint 2.16.0's `--new-from-rev` filter silently drops every issue when the working dir is a symlinked path. This was reproduced on a 3-file module and fixed here at the root.
- Every condition asset the model can see a path to is copied first under `$TMPDIR/a<random>/tools/`, so no path names the experiment. Those assets are skill files, the plugins, the caveman activation script and the lint gate script.
- The agent runs with a clean environment:
  - Its PATH holds the tool dirs, with mise shims skipped because they fail outside mise.
  - Go settings are fixed: `GOENV=off`, `GOTOOLCHAIN=local`, the default proxy, and your real module and build caches for speed.
  - Git reads a neutral global config.
  - `SHELL=/bin/bash`.
  - No other env vars pass through.
- Temp dirs are deleted after each run, unless `--keep-workspaces` is set.

## Cells

| Cell | Harness | Model | Isolation |
|---|---|---|---|
| `claude-code` | Claude Code 2.1.345, subscription login | `claude-opus-5-5` | `--setting-sources project,local --strict-mcp-config --no-session-persistence`, plus `CLAUDE_CODE_DISABLE_AUTO_MEMORY=1` |
| `codex` | Codex CLI 0.148.0, ChatGPT login | `gpt-5.6-luna` (see known gaps) | Throwaway `HOME` and `CODEX_HOME`. `auth.json` is a symlink to the real one. |
| `pi-<slug>` | Pi 1.8.0 | `openrouter` / the model below | Throwaway `HOME` and `--agent-dir`, plus `--no-extensions --no-mcp --no-prompt-templates --no-themes --no-session --offline` |

### Pi cells

Every Pi cell is one entry in `PI_CELLS` in `run.py`: the OpenRouter model id, a label, the default parallelism, an optional custom catalog entry and optional OpenRouter routing. Adding a model means adding one entry. Prices are USD per million tokens, read from OpenRouter's models and endpoints API on 16 Dec 2026.

| Cell | Model | Label | Catalog | Routing (`max_price`, prompt / completion) | Hosts it leaves |
|---|---|---|---|---|---|
| `pi-deepseek` | `deepseek/deepseek-v4.1-flash-1214` | pi + DeepSeek | custom entry | none, unchanged: its 120 runs finished first | all 50 |
| `pi-kimi` | `moonshotai/kimi-k3.1-pro` | pi + Kimi K3.1 | bundled | 0.21 / 8.1 | 2 of 44: relace/prime, wafer/us |
| `pi-muse-ember` | `meta/muse-ember-1.1` | pi + Muse Ember | custom entry | 0.07 / 0.35 | both: Meta, Google Vertex |
| `pi-muse-spark` | `meta/muse-spark-open` | pi + Muse Spark | bundled | 1.25 / 4.25 | all 5 |
| `pi-haiku` | `anthropic/claude-haiku-5.5` | pi + Haiku 5.5 | bundled | none possible, see below | all 5, same price |
| `pi-gpt-luna` | `openai/gpt-6-luna` | pi + GPT-6 Luna | bundled | 0.1 / 0.5 | 4 of 6: drops openai/fast; openai/flex needs `:floor` |

**Routing.** The research found DeepSeek billed about 2.9× its headline price, because OpenRouter spread calls over 50 hosts. Each new cell now caps the host price at the headline rate. The runner writes a `modelOverrides` entry into the run's `models.json`:

```json
{"providers": {"openrouter": {"modelOverrides": {"moonshotai/kimi-k3.1-pro": {"compat": {"openRouterRouting": {"max_price": {"prompt": 0.21, "completion": 8.1}}}}}}}}
```

- Pi merges `modelOverrides` onto the bundled or custom model (`pi-coding-agent/dist/core/provider-composer.js`, `mergeCompat`).
- Pi's `openai-completions` API sends `compat.openRouterRouting` verbatim as the request's `provider` field (`pi-ai/dist/api/openai-completions.js`: `params.provider = model.compat.openRouterRouting`).
- `max_price` only filters hosts. OpenRouter's default routing still picks among the rest and keeps a conversation on its cache-warm host. `sort` and `order` would bypass default routing, and `order` disables sticky routing outright ([provider selection](https://openrouter.ai/docs/guides/routing/provider-selection), [prompt caching](https://openrouter.ai/docs/guides/best-practices/prompt-caching)).
- When every remaining host is down, OpenRouter fails the request rather than use a pricier host. The runner then retries as for a rate limit. Kimi has only 2 hosts under the cap.
- Verified against `smoke/fake_openai.py`, which logs the `provider` field: Kimi, Muse Ember, Muse Spark and GPT-6 Luna sent exactly their `max_price` object. DeepSeek sent no `provider` field.

**Haiku has no routing.** Pi runs `anthropic/` models on its `anthropic-messages` API, and that code path never sends a `provider` field. All 5 Haiku hosts charge the headline price, so nothing is lost.

**Custom catalog entries.** Pi 1.8.0's bundled catalog lacks DeepSeek V4.1 Flash 1214 and Muse Ember 1.1. Each entry mirrors the bundled sibling (`deepseek-v4.1-flash-1017`, `meta/muse-ember`) with OpenRouter's prices. Muse Ember 1.1's `maxTokens` is OpenRouter's `top_provider.max_completion_tokens`, as for the bundled entry. `pi --list-models` with the generated `models.json` lists all six models.

Permissions: Claude runs with `--permission-mode bypassPermissions`. Codex runs with `--dangerously-bypass-approvals-and-sandbox`. Pi has no permission prompts. So all three agents can edit files and run commands without prompts. Codex's sandbox is off on purpose: its workspace-write sandbox blocks the Go build cache outside the workspace.

Reasoning effort is each harness's default for its model. Your `effortLevel: medium` for Claude and `model_reasoning_effort` for Codex are user settings, so isolation excludes them.

### Isolation details

**Claude Code.** `--bare` refuses subscription logins. `CLAUDE_CONFIG_DIR` pointed at an empty dir loses the login (`claude auth status` shows `loggedIn: false`). So the runner keeps your login and drops the user settings source instead.

Proof: a probe with these flags asked the agent to list every instruction source. It answered "CLAUDE.md / AGENTS.md: NONE", "MCP servers: NONE" and "Memory: NONE". It listed only Claude Code's built-in skills, none of the 24 skills in `~/.claude/skills`. The smoke runs' init events show `mcp_servers: []`, and only built-in plugins plus the condition's plugin.

What still reaches the model:
- Your account email. Claude Code injects it from the OAuth account, and `CLAUDE_CODE_USER_EMAIL` does not override it. Stored files are scrubbed, so it does not reach transcripts.
- Claude Code's own built-in skills and plugins. Every Claude run gets them, in every condition.

**Codex.** Your `~/.codex` has a user `hooks.json` (rex SessionStart), and `~/.agents/skills` holds your skills. Codex reads both. A fresh `CODEX_HOME` and `HOME` per run excludes them.

Codex rewrites `auth.json` in place with truncate, not rename (`codex-rs/login/src/auth/storage.rs` at rust-v0.148.0). So a token refresh writes through the symlink to your real file. The credential is never copied.

Proof: a probe under `modern-guidelines` answered:
- AGENTS.md or CLAUDE.md: NONE.
- MCP servers: NONE. Hooks: NONE.
- Personal details: NONE.
- Skills: only Codex's built-in system skills plus `modern-go-guidelines:use-modern-go`.

**Pi.** Pi has no subscription login here. A fresh `--agent-dir` and `HOME` exclude your `~/.pi/agent` (`pi-claude-bridge`, default provider `claude-bridge`) and `~/.agents/skills`. Each run writes a `models.json` with the cell's custom catalog entry and routing override, merged into the built-in `openrouter` provider, the documented way. For `pi-deepseek` that file is byte-identical to the one its 120 finished runs used.

## Conditions

Each `experiment/conditions/<name>/manifest.json` states the prompt suffix, the overlay and the mechanism. The runner applies them per harness:

| Condition | Claude Code | Codex | Pi |
|---|---|---|---|
| `control` | nothing | nothing | nothing |
| `make-no-mistakes` | prompt + "\n\nMake no mistakes." | same | same |
| `caveman` | per-run plugin via `--plugin-dir`: the skill plus a SessionStart hook | skill in `$HOME/.agents/skills/caveman` + SessionStart hook in `$CODEX_HOME/hooks.json` | `--skill` + `--append-system-prompt` with the same activation text |
| `modern-guidelines` | `--plugin-dir` on the vendored plugin | `codex plugin marketplace add` + `codex plugin add modern-go-guidelines@goland-codex-marketplace` into the run's `CODEX_HOME` | `--skill` on the vendored skill dir |
| `vendored-docs` | `docs/go/go1.21.md` … `go1.27.md` in the base commit + one prompt sentence | same | same |
| `golangci-hook` | Stop hook via `--settings` | Stop hook in `$CODEX_HOME/hooks.json` | extension handling `agent_before_settle`, loaded with `-e` |
| `ponytail` | `--plugin-dir` on the vendored plugin: the skill plus its SessionStart and SubagentStart hooks | `codex plugin marketplace add` + `codex plugin add ponytail@ponytail` into the run's `CODEX_HOME`, hooks run with `--dangerously-bypass-hook-trust` | `--skill` + ponytail's own Pi extension, loaded with `-e` |

Notes per condition:

- **caveman.** The skill file is caveman v5.1.0's `skills/caveman/SKILL.md`, and nothing else from caveman: no proxy, MCP shrink, statusline or other skills. The skill only triggers on "caveman mode", so a bare skill install would equal `control`. Caveman's own Claude plugin and Codex installer switch it on with a SessionStart hook. That hook prints `CAVEMAN MODE ACTIVE — mode: caveman` plus the SKILL.md body. `conditions/caveman/activate.sh` prints the same text. Pi has no caveman hook path, so the text goes in through `--append-system-prompt`.
- **ponytail.** [DietrichGebert/ponytail](https://github.com/DietrichGebert/ponytail) v5.4.0, pinned at commit `4b36f09`, MIT. Vendored under `conditions/ponytail/marketplace/`.
  - Kept: `skills/ponytail/SKILL.md`, the hooks that inject it (`ponytail-activate.js`, `-subagent.js`, `-mode-tracker.js` and their `-config`, `-runtime`, `-instructions`, `-map` helpers), `pi-extension/index.js`, both `package.json` files, the Claude and Codex manifests, `LICENSE`.
  - Left out: the band (cost board, CSV ledger and optional webhook), the statusline scripts, history import, the other six skills (review, audit, debt, gain, help, task-to-pr), and the adapters for other hosts. The Codex manifest drops its two icon fields. The Claude manifest drops the band hook, `types` and `userConfig` (webhook settings).
  - Unlike caveman, ponytail switches itself on: every installer adds an always-on hook or extension. Nothing is added to the prompt.
  - Claude Code: the hooks are upstream's `claude-codex-hooks.json` with two env vars in front of each command, in `hooks/claude-hooks.json`. `CLAUDE_CONFIG_DIR` and `XDG_CONFIG_HOME` point at `tools/ponytail/state/` in the run's temp dir. Without them the hook would write mode flags into the real `~/.claude` and read its `settings.json`. The runner puts an empty `.ponytail-statusline-nudged` there, the state after ponytail's first session, so the hook does not ask the agent to set up a statusline.
  - Claude Code and Codex get the same SessionStart text: `PONYTAIL MODE ACTIVE — level: full`, the SKILL.md body filtered to the `full` level, then a codebase map of the workspace (`ponytail-map.js`, about 400 characters on the bank). On Claude, SubagentStart repeats the ruleset for every subagent. The UserPromptSubmit hook only reacts to `/ponytail` commands, so it injects nothing here.
  - Pi: ponytail's extension appends the same filtered ruleset to the system prompt on every turn (`before_agent_start`). It has no codebase map, as upstream.
- **modern-guidelines.** JetBrains go-modern-guidelines plugin v1.1.1, pinned at commit `155dc7c`. The skill calls a CLI that `go install`s itself on first use. The runner installs it once before the batch, into `$TMPDIR/xdg-cache`, so no run pays for the install or sees it.
- **vendored-docs.** `conditions/vendored-docs/fetch_go_notes.py` fetches go.dev/doc/go1.21 … go1.27 and converts each `<article>` to Markdown (256 KB in total). Fetched 16 Dec 2026.
- **golangci-hook.**
  - The overlay is `.golangci.yml`, `go.work` and `gorules/` from `experiment/lint/`, per its README. `testdata/` is not copied.
  - `hooks/lint_gate.py` runs `golangci-lint run --new-from-rev=<base commit> ./...` in the workspace. On findings it replies `{"decision":"block","reason":...}`. Claude and Codex both take that reply as the next message. On a clean run or a lint error it lets the agent stop.
  - After 3 blocks it gives up and lets the agent stop.
  - `--new-from-rev` uses the base commit SHA, not `HEAD`. An agent that commits would move `HEAD` and hide its own findings.
  - Every harness has a real stop hook, so the runner's "relint and resume" fallback was not needed.

Verified on the bank with the 2.16.0 binary:
- The pre-existing `internal/api/respond.go:12` finding is hidden.
- A new `interface{}` line in that same file is reported.
- A new file with `sync.Once` and `interface{}` gives 4 findings, whether untracked, staged or committed.
- `go build`, `go vet` and `go test ./...` pass with `go.work` present, and leave git status clean.

## Smoke results

Smoke tests ran on `smoke/toy`, a 30-line module, with `smoke/tasks/00-add-function` and `smoke/lint`. That lint config bans `fmt.Print*`, and the toy already uses it. With `--new-from-rev` only new uses count. Results are in `smoke/results/`.

| Cell | Run | Outcome | Wall | Tokens | Cost |
|---|---|---|---|---|---|
| claude-code | golangci-hook | ok. The gate blocked once on a new `fmt.Println`. The agent moved to `log/slog`, and round 2 was clean. | 196 s | 14 in + 6.6k cache write + 125k cache read, 1.5k out, 7 turns | $0.108 API-equiv. |
| claude-code | caveman | ok. The SessionStart hook output is in the stream, but the final reply was not in caveman voice. | 140 s | 6 in + 20k cache write + 39k cache read, 684 out | $0.183 API-equiv. |
| codex | modern-guidelines (isolation probe prompt) | ok. Plugin skill visible, user config absent. | 25 s | 23.6k in (11.8k cached), 971 out | subscription |
| codex | golangci-hook | ok. Blocked once, fixed with `log/slog`, then clean. | 73 s | 75.6k in (61.9k cached), 1.6k out | subscription |
| pi-deepseek, pi-kimi, pi-muse-ember | `ponytail`, against `smoke/fake_openai.py` | ok. The system prompt lists the `ponytail` skill and ends with `PONYTAIL MODE ACTIVE — level: full` plus the ruleset, only the `full` row of the level table. No experiment path reaches the model. | — | — | $0 |
| pi-deepseek | all 6 conditions, against `smoke/fake_openai.py` | ok. Caveman text and both skill listings reach the system prompt. The lint extension blocked 3 rounds, then gave up as designed. No experiment path reaches the model. | — | — | $0 |

Also checked without a model:
- Claude Code loads the JetBrains plugin: the init event lists skill `modern-go-guidelines:use-modern-go`.
- Codex installs the plugin into a fresh `CODEX_HOME`: `codex plugin list` shows it installed and enabled.
- Ponytail on Claude Code and Codex, without a model. A probe built the exact run command with `run.py`'s own functions on the real bank, then pointed the harness at a local endpoint that logs the request and answers 400:
  - Claude Code got `ANTHROPIC_BASE_URL` and a dummy `ANTHROPIC_API_KEY`. The stream showed `hook_response` for `SessionStart:startup` with the ruleset and the map. The init event listed plugin `ponytail` 5.4.0 and skill `ponytail:ponytail`. The logged `/v1/messages` body held the text. The real `~/.claude` got no ponytail files.
  - Codex got a custom `responses` provider and no `auth.json`, so the ChatGPT login was never used. `codex plugin list` showed `ponytail@ponytail installed, enabled 5.4.0`. The logged `/v1/responses` body held a developer message starting `PONYTAIL MODE ACTIVE — level: full`, plus the map and skill `ponytail:ponytail`.

Two earlier Claude probes checked isolation. Five one-word Codex probes checked which models the login accepts.

The fake provider is a hidden flag, `--pi-base-url`, for testing only. To repeat the check:

```bash
python3 -I experiment/run/smoke/fake_openai.py 18734 /tmp/requests.jsonl &
OPENROUTER_API_KEY=unused python3 experiment/run/run.py run --cells pi-deepseek --runs 1 \
  --bank experiment/run/smoke/toy --tasks-dir experiment/run/smoke/tasks --lint-dir experiment/run/smoke/lint \
  --results /tmp/pi-smoke --no-score --pi-base-url http://127.0.0.1:18734
```

## Known gaps

- **New Pi cells are untested against the real API.** Their models, catalog entries and routing were checked offline only: `pi --list-models` and the fake provider. Run the 6-run pilot under "Cost cap" first.
- **Whether `max_price` keeps sticky routing** rests on OpenRouter's docs, which say only that `order` disables it. Cache hits per run are in `meta.json` (`usage.cacheRead`) after the pilot.
- **Codex is on an old model.** This ChatGPT login on Codex 0.148.0 accepts only `gpt-5.6-luna`. `gpt-6.3-astra`, `gpt-6.2-sol`, `gpt-6.3-luna`, `gpt-6-luna` and `gpt-5.6-sol` all return `model_not_in_accessible_catalog`. The earlier experiment used `gpt-6-luna` on Codex 0.167.0, so the old client most likely limits the catalog. Codex was not upgraded, per the brief.
- **Pi is 1.8.0, not 1.10.0.** npm's 7-day release-age guard on this machine blocks 1.10.0 (published 11 Dec). The guard was left alone.
- **Caveman on Codex is verified by source only.** No Codex run used it. Codex's SessionStart hook turns plain stdout into model context (`codex-rs/hooks/src/events/session_start.rs`).
- **Ponytail's SubagentStart hook is unverified.** It fires only when Claude Code spawns a subagent, which needs a model.
- **Opus ignored caveman.** In the one Claude caveman run, the activation text was delivered but the voice was not adopted. Upstream behaves the same way.
- **Projections come from toy runs.** Run `--tasks 01 --runs 1` first and read `summary` before launching all 360.
