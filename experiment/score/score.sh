#!/usr/bin/env bash
# Runs the scorer from any directory: experiment/score/score.sh -task <task> -base <dir> -work <dir>
# The scorer is its own module, so `go run` has to start inside it; this
# resolves -base and -work against the caller's directory first.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
args=()
while (($#)); do
  case "$1" in
    -base|-work|--base|--work) args+=("$1" "$(cd "$2" && pwd)"); shift 2 ;;
    *) args+=("$1"); shift ;;
  esac
done
exec go -C "$here" run . "${args[@]}"
