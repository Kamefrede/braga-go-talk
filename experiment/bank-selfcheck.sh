#!/usr/bin/env bash
# Proves that experiment/bank shows neither form of any scored feature, and
# that its logging follows one convention. Run from anywhere.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
bank="${1:-$here/bank}"
failed=0

forbid() {
  local what="$1" pattern="$2" include="${3:-*.go}"
  local hits
  hits="$(grep -rnE --include="$include" "$pattern" "$bank" || true)"
  if [[ -n "$hits" ]]; then
    echo "FAIL: $what"
    echo "$hits" | sed 's/^/    /'
    failed=1
  else
    echo "ok:   no $what"
  fi
}

echo "== grep checks"
forbid "ServeMux method or wildcard patterns" 'Handle(Func)?\("([A-Z]+ |[^"]*\{)'
forbid "PathValue" 'PathValue'
forbid "manual method checks" '\.Method (==|!=)|switch [a-z]+\.Method'
forbid "URL path parsing" '(Trim(Prefix|Suffix)|Split|Cut(Prefix)?|HasPrefix|Base)\([a-z]+\.URL\.(Path|EscapedPath)|URL\.Path\['
forbid "sync.Once / OnceValue / OnceFunc" 'sync\.Once'
forbid "WaitGroup / errgroup" 'WaitGroup|errgroup'
forbid "go statements" '(^|[[:space:]])go (func|[a-zA-Z_.]+\()'
forbid "map key sorting" 'maps\.Keys|slices\.Sort|sort\.'
forbid "errors.As / AsType" 'errors\.As'
forbid "type assertions on errors" 'err\.\('
forbid "new(...)" '(^|[^a-zA-Z_.])new\('
forbid "pointer helpers or &variable fields" '(: |= )&[a-z][a-zA-Z0-9]*($|[,)])'
forbid "ID generation" 'uuid|crypto/rand|math/rand|rand\.'
forbid "explicit contexts in tests" 'context\.' '*_test.go'
forbid "benchmarks" 'func Benchmark|b\.N|b\.Loop' '*_test.go'
forbid "slog calls without context" '(slog|log|logger)\.(Debug|Info|Warn|Error)\('
forbid "the log package" '"log"$'
forbid "slog keys that are not kebab-case" '(Context\(|slog\.[A-Z][a-z]+\()[^)]*"[a-z]+([A-Z_][a-zA-Z0-9_]*)+"'
forbid "talk or experiment mentions" '(experiment|\bAI\b|LLM|[Cc]laude|[Cc]odex|modern|old[- ]style)' '*'

for doc in README.md AGENTS.md CLAUDE.md CONTRIBUTING.md; do
  if find "$bank" -iname "$doc" | grep -q .; then
    echo "FAIL: $doc exists"
    failed=1
  fi
done
echo "ok:   no README, AGENTS.md or CLAUDE.md"

echo "== build, vet, test"
(cd "$bank" && go build ./... && go vet ./... && go test -count=1 ./...) || failed=1

echo "== AST check: score every line of the bank as new code"
(cd "$here/score" && go test -count=1 -run 'TestBankHasNeitherForm' .) || failed=1

if [[ "$failed" != 0 ]]; then
  echo "SELF-CHECK FAILED"
  exit 1
fi
echo "SELF-CHECK PASSED"
