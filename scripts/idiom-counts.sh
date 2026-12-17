#!/usr/bin/env bash
# Counts old-form versus new-form Go idioms three ways. The GitHub file counts feed the deck's frequency slide.
#
#   idiom-counts.sh github [rounds] [gap-seconds]   GitHub REST code search (legacy engine), file counts
#   idiom-counts.sh sourcegraph                     Sourcegraph public search, exact regex, match counts
#   idiom-counts.sh local <dir-of-clones>           ripgrep over local clones, non-vendored, non-generated
#
# All modes print tab-separated rows to stdout.
set -uo pipefail

IFS= read -r -d '' github_queries <<'Q' || true
p1.old.a	"wg.Add(1)" language:go
p1.old.b	"wg.Add(1)" "defer wg.Done()" "go func" language:go
p1.old.c	"Add(1)" "Done()" "go func" "sync.WaitGroup" language:go NOT errgroup
p1.new.a	"wg.Go(" language:go
p1.new.b	"wg.Go(func" "sync.WaitGroup" language:go NOT errgroup
p1.new.c	"Go(func" "sync.WaitGroup" language:go NOT errgroup
p2.old	"sync.Once" "Do(func" language:go
p2.new.a	"sync.OnceValue" language:go
p2.new.b	"sync.OnceValues" language:go
p2.new.c	"sync.OnceFunc" language:go
p3.old.a	"sort.Strings(" language:go
p3.old.b	"sort.Strings(keys)" language:go
p3.new	"slices.Sorted(maps.Keys(" language:go
p4.old	"for i := 0; i < b.N; i++" language:go
p4.new	"for b.Loop()" language:go
p5.old	"context.Background()" language:go filename:_test.go
p5.new	"t.Context()" language:go filename:_test.go
p6.old	"errors.As(" language:go
p6.new	"errors.AsType" language:go
p7.old	"github.com/google/uuid" language:go
p7.new	"uuid.New" language:go NOT "google/uuid" NOT "gofrs/uuid" NOT "satori/go.uuid" NOT "pborman/uuid"
p8.old.a	"r.Method ==" language:go
p8.old.b	"r.Method !=" language:go
p8.new.a	"HandleFunc(\"GET /" language:go
p8.new.b	"r.PathValue(" language:go
p9.old	"map[string]interface{}" language:go
p9.new	"map[string]any" language:go
Q

# id, regex, scope (src = all non-test-only files, test = _test.go files only)
IFS= read -r -d '' regexes <<'Q' || true
p1.old	\.Add\(1\)\s*\n\s*go func\(	src
p1.oldd	defer [\w.]+\.Done\(\)	src
p1.new	\.Go\(func\(\) \{	src
p2.old	\bsync\.Once\b[^VF]	src
p2.new	\bsync\.Once(Value|Values|Func)\b	src
p3.old	\bsort\.Strings\(	src
p3.new	\bslices\.Sorted\(maps\.Keys\(	src
p4.old	for \w+ := 0; \w+ < \w+\.N; \w+\+\+	test
p4.new	for \w+\.Loop\(\)	test
p5.old	\bcontext\.Background\(\)	test
p5.new	\b(t|b|tb|f)\.Context\(\)	test
p6.old	\berrors\.As\(	src
p6.new	\berrors\.AsType\[	src
p7.old	"github\.com/google/uuid"	src
p7.new	^\s*(import\s+)?"uuid"\s*$	src
p8.old	\.Method (==|!=)	src
p8.new.a	Handle(Func)?\("(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) /	src
p8.new.b	\.PathValue\(	src
p9m.old	map\[string\]interface\{\}	src
p9m.new	map\[string\]any\b	src
Q

github_search() {
  local q=$1 attempt out
  for attempt in 1 2 3 4 5 6; do
    if out=$(gh api -X GET search/code -f q="$q" -f per_page=1 \
        --jq '"\(.total_count)\t\(.incomplete_results)"' 2>/dev/null); then
      printf '%s\n' "$out"
      return 0
    fi
    sleep $((attempt * 20))
  done
  printf 'ERROR\tERROR\n'
}

# Columns: round, utc time, id, total_count, incomplete_results, query
run_github() {
  local rounds=${1:-1} round_gap=${2:-60} r id q
  for ((r = 1; r <= rounds; r++)); do
    while IFS=$'\t' read -r id q; do
      [[ -z $id ]] && continue
      printf '%s\t%s\t%s\t%s\t%s\n' "$r" "$(date -u +%H:%M:%S)" "$id" "$(github_search "$q")" "$q"
      sleep 7
    done <<<"$github_queries"
    if ((r < rounds)); then sleep "$round_gap"; fi
  done
}

# Columns: id, matchCount, repositoriesCount, warnings, query
run_sourcegraph() {
  local id re scope extra q out
  while IFS=$'\t' read -r id re scope; do
    [[ -z $id ]] && continue
    extra=""
    [[ $scope == test ]] && extra='file:_test\.go$'
    q="lang:go count:all context:global -file:(^|/)vendor/ $extra /$re/"
    for _ in 1 2 3; do
      out=$(curl -s -m 180 -G 'https://sourcegraph.com/.api/search/stream' \
        --data-urlencode "q=$q" -H 'Accept: text/event-stream' |
        grep -A1 '^event: progress' | grep '^data:' | tail -1 | sed 's/^data: //')
      [[ -n $out ]] && break
      sleep 15
    done
    [[ -z $out ]] && out="{}"
    printf '%s\t%s\t%s\t%s\t%s\n' "$id" \
      "$(jq -r '.matchCount // "ERROR"' <<<"$out")" \
      "$(jq -r '.repositoriesCount // "ERROR"' <<<"$out")" \
      "$(jq -r '[.skipped[]? | select(.severity != "info") | .title] | join("; ")' <<<"$out")" \
      "$q"
  done <<<"$regexes"
}

# Columns: id, occurrences, files, occurrences without golang/go, files without golang/go, regex
run_local() {
  local dir=$1 tmp id re scope list
  tmp=$(mktemp -d)
  cd "$dir" || return 1
  rg --files -g '*.go' -g '!**/vendor/**' -g '!**/testdata/**' -g '!**/third_party/**' . | sort >"$tmp/all"
  xargs rg -l -m1 '^// Code generated .* DO NOT EDIT\.$' <"$tmp/all" | sort >"$tmp/gen"
  comm -23 "$tmp/all" "$tmp/gen" >"$tmp/src"
  grep '_test\.go$' "$tmp/src" >"$tmp/test"
  echo "go files: $(wc -l <"$tmp/all") generated: $(wc -l <"$tmp/gen") counted: $(wc -l <"$tmp/src")" >&2
  printf 'id\tocc\tfiles\tocc_no_golang_go\tfiles_no_golang_go\tregex\n'
  while IFS=$'\t' read -r id re scope; do
    [[ -z $id ]] && continue
    list="$tmp/$scope"
    xargs rg -U -c --with-filename -e "$re" <"$list" >"$tmp/hits"
    printf '%s\t%s\t%s\t%s\n' "$id" \
      "$(awk -F: '{s += $NF; n++} END {print s + 0 "\t" n + 0}' "$tmp/hits")" \
      "$(grep -v '^\./golang_go/' "$tmp/hits" | awk -F: '{s += $NF; n++} END {print s + 0 "\t" n + 0}')" \
      "$re"
  done <<<"$regexes"
}

case ${1:-} in
github) shift; run_github "$@" ;;
sourcegraph) run_sourcegraph ;;
local) run_local "$2" ;;
*) echo "usage: $0 github [rounds] [gap] | sourcegraph | local <dir>" >&2; exit 2 ;;
esac
