#!/usr/bin/env bash
# AI side of the review comparison.
#
# For each diff, N headless runs of the Pi coding agent with Kimi K3.1 Pro
# through OpenRouter. Each run gets a temp copy of base/ with the diff applied,
# plus prompt.md and change.diff, and read-only tools so it can open the files.
# Per run it records wall time, tokens, cost, and the score against answers.json.
#
# Usage: ai.sh [--dry-run] [-n RUNS] [small medium large]
#   --dry-run  set up every run and print the exact command, but do not call Pi
#   -n RUNS    runs per diff (default 10)
# Env: OPENROUTER_API_KEY (required unless --dry-run), PI (binary, default pi),
#      PI_MODEL (default openrouter/moonshotai/kimi-k3.1-pro),
#      PI_THINKING (optional, passed as --thinking).
# Output: results/ai-<size>-run<NN>.json and .jsonl.gz, then report via score.py.
set -euo pipefail
review=$(cd "$(dirname "$0")" && pwd)
results="$review/results"
pi_bin=${PI:-pi}
model=${PI_MODEL:-openrouter/moonshotai/kimi-k3.1-pro}
dry_run=false
runs=10
sizes=()

while (($#)); do
  case $1 in
    --dry-run) dry_run=true ;;
    -n) runs=$2; shift ;;
    small|medium|large) sizes+=("$1") ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
  shift
done
((${#sizes[@]})) || sizes=(small medium large)

if ! $dry_run && [[ -z ${OPENROUTER_API_KEY:-} ]]; then
  echo "OPENROUTER_API_KEY is not set" >&2
  exit 1
fi
mkdir -p "$results"

pi_args=(
  -p --mode json
  --model "$model"
  --no-session --no-context-files --no-extensions --no-skills
  --no-prompt-templates --no-themes --no-mcp --no-approve
  --tools read,grep,find,ls
)
[[ -n ${PI_THINKING:-} ]] && pi_args+=(--thinking "$PI_THINKING")
pi_args+=(@prompt.md @change.diff
  "Review change.diff using the rule in prompt.md. The current directory already has the change applied.")

now() { python3 -c 'import time; print(time.time())'; }

for size in "${sizes[@]}"; do
  for i in $(seq -f '%02g' 1 "$runs"); do
    work=$(mktemp -d)
    cp -R "$review/base/." "$work/"
    (cd "$work" && patch -p1 -s < "$review/diffs/$size.diff")
    cp "$review/prompt.md" "$work/prompt.md"
    cp "$review/diffs/$size.diff" "$work/change.diff"
    out="$results/ai-$size-run$i"

    if $dry_run; then
      printf '# %s run %s\ncd %q && %q' "$size" "$i" "$work" "$pi_bin"
      printf ' %q' "${pi_args[@]}"
      printf ' > %q 2> %q\n' "$out.jsonl" "$out.stderr"
      rm -rf "$work"
      continue
    fi

    start=$(now)
    (cd "$work" && "$pi_bin" "${pi_args[@]}" > "$out.jsonl" 2> "$out.stderr") || true
    end=$(now)
    seconds=$(python3 -c "print(f'{$end - $start:.3f}')")
    python3 "$review/score.py" pi "$size" "$out.jsonl" "$seconds" > "$out.json"
    gzip -f "$out.jsonl"
    [[ -s $out.stderr ]] || rm -f "$out.stderr"
    jq -r '"\(.size) run '"$i"': \(.seconds)s, $\(.cost_usd), caught \(.caught)/\(.total), false positives \(.false_positives|length)\(if .error then ", ERROR: \(.error)" else "" end)"' "$out.json"
    rm -rf "$work"
  done
done

$dry_run || python3 "$review/score.py" report "$results"
