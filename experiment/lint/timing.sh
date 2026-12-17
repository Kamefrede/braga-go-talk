#!/usr/bin/env bash
# Usage: timing.sh <go-project-dir>
# Copies the project to a temp dir, adds this lint setup at its root, and
# reports the median wall time of 5 cold-cache and 5 warm-cache runs of
# `golangci-lint run ./...`. "Cold" clears golangci-lint's cache only; the Go
# build cache stays warm.
set -euo pipefail
src=$(cd "$1" && pwd)
lint=$(cd "$(dirname "$0")" && pwd)
gcl=${GOLANGCI_LINT:-golangci-lint}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R "$src"/. "$work"/
rm -rf "$work/gorules" "$work/.golangci.yml" "$work/.golangci.yaml" "$work/go.work" "$work/go.work.sum"
cp -R "$lint/.golangci.yml" "$lint/go.work" "$lint/gorules" "$work"/
cd "$work"
lines=$(find . -name '*.go' -not -path './gorules/*' -not -path '*/testdata/*' -print0 | xargs -0 cat | wc -l | tr -d ' ')
echo "project: $src ($lines lines of Go, excluding testdata)"
"$gcl" version

median() { sort -n | awk '{a[NR]=$1} END {print a[int((NR+1)/2)]}'; }
run_once() {
  local start end
  start=$(python3 -c 'import time; print(time.time())')
  "$gcl" run ./... >/dev/null 2>&1 || true
  end=$(python3 -c 'import time; print(time.time())')
  python3 -c "print(f'{$end - $start:.2f}')"
}

"$gcl" run ./... > "$work/findings.txt" 2>&1 || true
echo "findings: $(grep -cE '^[^ ].*\.go:[0-9]+:' "$work/findings.txt" || true)"
tail -12 "$work/findings.txt"

cold=(); warm=()
for _ in 1 2 3 4 5; do "$gcl" cache clean; cold+=("$(run_once)"); done
for _ in 1 2 3 4 5; do warm+=("$(run_once)"); done
echo "cold runs: ${cold[*]}  median: $(printf '%s\n' "${cold[@]}" | median) s"
echo "warm runs: ${warm[*]}  median: $(printf '%s\n' "${warm[@]}" | median) s"
