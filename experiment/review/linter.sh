#!/usr/bin/env bash
# Linter side of the review comparison.
#
# For each diff: apply it to a temp copy of base/, run golangci-lint with only
# sloglint and `key-naming-case: kebab`, time 10 warm runs, and score the
# findings against diffs/answers.json. Two configs are run:
#   one-line  - the rule only; golangci-lint's default output limits apply
#   unlimited - the same rule plus `max-same-issues: 0`, so no repeat is hidden
# Then a probe settles which constant keys sloglint can check.
#
# Usage: linter.sh            (GOLANGCI_LINT overrides the binary)
# Output: results/linter-<size>.json, results/linter-<size>-oneline.json,
#         results/probe-constants.txt
set -euo pipefail
review=$(cd "$(dirname "$0")" && pwd)
gcl=${GOLANGCI_LINT:-golangci-lint}
runs=${RUNS:-10}
results="$review/results"
mkdir -p "$results"
export GOWORK=off GOFLAGS=-mod=mod

oneline_config='version: "2"
linters:
  default: none
  enable: [sloglint]
  settings:
    sloglint:
      key-naming-case: kebab
'
unlimited_config="$oneline_config"'issues:
  max-same-issues: 0
  max-issues-per-linter: 0
  uniq-by-line: false
'

now() { python3 -c 'import time; print(time.time())'; }

lint_json() { "$gcl" run --output.json.path=stdout --output.text.path=/dev/null --show-stats=false ./... 2>/dev/null || true; }

"$gcl" version
for size in small medium large; do
  work=$(mktemp -d)
  cp -R "$review/base/." "$work/"
  (cd "$work" && patch -p1 -s < "$review/diffs/$size.diff")
  cd "$work"

  printf '%s' "$oneline_config" > .golangci.yml
  lint_json > oneline.json
  python3 "$review/score.py" linter "$size" oneline.json 0 > "$results/linter-$size-oneline.json"

  printf '%s' "$unlimited_config" > .golangci.yml
  "$gcl" cache clean
  start=$(now); lint_json > findings.json; end=$(now)
  cold=$(python3 -c "print(f'{$end - $start:.3f}')")
  times=()
  for _ in $(seq "$runs"); do
    start=$(now); lint_json > /dev/null; end=$(now)
    times+=("$(python3 -c "print(f'{$end - $start:.3f}')")")
  done
  python3 "$review/score.py" linter "$size" findings.json "${times[@]}" \
    | jq --argjson cold "$cold" '. + {seconds_cold_first_run: $cold}' > "$results/linter-$size.json"
  jq -r '"\(.size): caught \(.caught)/\(.total), false positives \(.false_positives|length), median \(.seconds_median)s (cold \(.seconds_cold_first_run)s), missed: \([.missed[].key]|join(", "))"' "$results/linter-$size.json"
  jq -r '"  one-line config, default output limits: caught \(.caught)/\(.total), other sloglint findings \(.other_rule_findings|length)"' "$results/linter-$size-oneline.json"
  cd "$review"
  rm -rf "$work"
done

# Probe: which constant keys does sloglint resolve?
probe=$(mktemp -d)
mkdir -p "$probe/logkeys" "$probe/app"
printf 'module example.com/probe\n\ngo 1.27\n' > "$probe/go.mod"
cat > "$probe/logkeys/keys.go" <<'EOF'
package logkeys

const PaymentID = "paymentID"
EOF
cat > "$probe/app/keys.go" <<'EOF'
package app

const keyOtherFile = "otherFile"
EOF
cat > "$probe/app/app.go" <<'EOF'
package app

import (
	"log/slog"

	"example.com/probe/logkeys"
)

const keySameFile = "sameFile"

func Log() {
	slog.Info("same file constant", keySameFile, 1)
	slog.Info("other file, same package", keyOtherFile, 1)
	slog.Info("other package", logkeys.PaymentID, 1)
	slog.Info("attribute with other-package constant", slog.Int(logkeys.PaymentID, 1))
	slog.Info("literal", "literalKey", 1)
}
EOF
printf '%s' "$unlimited_config" > "$probe/.golangci.yml"
(cd "$probe" && "$gcl" run --output.text.print-issued-lines=false ./... 2>&1 || true) | tee "$results/probe-constants.txt"
cat "$probe/app/app.go" >> "$results/probe-constants.txt"
rm -rf "$probe"
