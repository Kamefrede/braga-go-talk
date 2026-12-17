#!/usr/bin/env bash
# Validates the bank, every fixture, and the scorer. Run from anywhere.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

echo "== bank self-check"
"$here/bank-selfcheck.sh"

echo "== scorer: vet and tests (base scores neither, modern fixtures all-modern, old fixtures all-old, syntax fallback)"
cd "$here/score"
test -z "$(gofmt -l . "$here/bank" "$here/fixtures")" || { gofmt -l . "$here/bank" "$here/fixtures"; exit 1; }
go vet ./...
go test -count=1 -v ./... 2>&1 | grep -E '^(=== RUN|--- |ok|FAIL|PASS)' | grep -v '=== RUN'
