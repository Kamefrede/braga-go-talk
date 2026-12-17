#!/usr/bin/env bash
# Copies the lint setup into a temp copy of this fixture module, the way it
# would sit at a project root, and runs golangci-lint with no extra flags.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
lint=$(dirname "$here")
gcl=${GOLANGCI_LINT:-golangci-lint}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R "$here"/. "$work"/
rm -f "$work/run.sh" "$work"/*.txt
cp -R "$lint/.golangci.yml" "$lint/go.work" "$lint/gorules" "$work"/
cd "$work"
"$gcl" version
"$gcl" run ./... || true
