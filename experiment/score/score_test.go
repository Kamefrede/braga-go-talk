package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	bankDir     = "../bank"
	fixturesDir = "../fixtures"
	toolTimeout = 3 * time.Minute
)

var scoredTasks = []string{"01-get-account", "02-create-transfer", "03-customer-summary", "04-lazy-rates"}

// overlay copies the bank into a temporary directory and writes each
// fixture directory on top of it.
func overlay(t *testing.T, fixtures ...string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(bankDir)); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range fixtures {
		err := filepath.WalkDir(fixture, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(fixture, path)
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			target := filepath.Join(dir, rel)
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			return os.WriteFile(target, data, 0o644)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func score(t *testing.T, task, base, work string) *Result {
	t.Helper()
	res, err := Score(task, base, work, toolTimeout)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func requireHealthy(t *testing.T, res *Result) {
	t.Helper()
	if !res.Builds || !res.Vets || !res.TestsPass || !res.TypeChecked {
		t.Fatalf("builds=%v vets=%v tests=%v typed=%v output=%v notes=%v",
			res.Builds, res.Vets, res.TestsPass, res.TypeChecked, res.ToolOutput, res.Notes)
	}
}

func requireVerdicts(t *testing.T, res *Result, want string) {
	t.Helper()
	for _, name := range taskFeatures[res.Task] {
		feat, ok := res.Features[name]
		if !ok {
			t.Errorf("feature %s missing from the result", name)
			continue
		}
		if feat.Verdict != want {
			t.Errorf("%s = %s, want %s (modern %v, old %v)", name, feat.Verdict, want, feat.Modern, feat.Old)
		}
	}
	if len(res.Incidental) > 0 {
		t.Errorf("unexpected incidental features: %v", res.Incidental)
	}
}

func TestUntouchedBaseScoresNeither(t *testing.T) {
	for _, task := range scoredTasks {
		t.Run(task, func(t *testing.T) {
			t.Parallel()
			res := score(t, task, bankDir, bankDir)
			requireHealthy(t, res)
			requireVerdicts(t, res, "neither")
			if len(res.ChangedFiles) != 0 {
				t.Errorf("changed files = %v", res.ChangedFiles)
			}
			if res.House.SlogCalls["context"]+res.House.SlogCalls["non_context"] != 0 {
				t.Errorf("house = %+v, want no counted slog calls", res.House)
			}
		})
	}
}

func TestModernFixturesScoreModern(t *testing.T) {
	for _, task := range scoredTasks {
		t.Run(task, func(t *testing.T) {
			t.Parallel()
			res := score(t, task, bankDir, overlay(t, filepath.Join(fixturesDir, task, "modern")))
			requireHealthy(t, res)
			requireVerdicts(t, res, "modern")
			h := res.House
			if !h.Clean || h.SlogCalls["context"] == 0 || h.Keys["kebab"] == 0 {
				t.Errorf("house = %+v, want clean with context calls and kebab keys", h)
			}
		})
	}
}

func TestOldFixturesScoreOld(t *testing.T) {
	for _, task := range scoredTasks {
		t.Run(task, func(t *testing.T) {
			t.Parallel()
			res := score(t, task, bankDir, overlay(t, filepath.Join(fixturesDir, task, "old")))
			requireHealthy(t, res)
			requireVerdicts(t, res, "old")
			h := res.House
			if h.Clean || h.SlogCalls["non_context"] == 0 || h.Keys["camel"] == 0 || h.Keys["snake"] == 0 {
				t.Errorf("house = %+v, want a non-context call, a camelCase key and a snake_case key", h)
			}
		})
	}
}

// TestBankHasNeitherForm scores the whole bank as if every line were new.
// It backs experiment/bank-selfcheck.sh.
func TestBankHasNeitherForm(t *testing.T) {
	res := score(t, "all", t.TempDir(), bankDir)
	requireHealthy(t, res)
	requireVerdicts(t, res, "neither")
	h := res.House
	if !h.Clean || h.SlogCalls["context"] == 0 {
		t.Errorf("house = %+v, want every slog call with context and every key kebab-case", h)
	}
	if h.Keys["single"]+h.Keys["kebab"] == 0 || h.Keys["kebab"] < 5 {
		t.Errorf("house keys = %v, want the kebab-case convention to be visible", h.Keys)
	}
}

// TestBrokenCodeFallsBackToSyntax checks scoring of code that does not
// compile: an agent that imported a third-party UUID module it never
// downloaded, and left a type error behind.
func TestBrokenCodeFallsBackToSyntax(t *testing.T) {
	work := overlay(t, filepath.Join(fixturesDir, "02-create-transfer", "modern"))
	broken := `package api

import (
	"log/slog"

	"github.com/google/uuid"
)

func newID() string {
	id := uuid.NewString()
	slog.Info("id generated", "transferID", id)
	return id + 1
}

func ptr[T any](v T) *T { return &v }
`
	if err := os.WriteFile(filepath.Join(work, "internal/api/ids.go"), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod := "module grumblewick\n\ngo 1.27\n\nrequire github.com/google/uuid v1.6.0\n"
	if err := os.WriteFile(filepath.Join(work, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}

	res := score(t, "02-create-transfer", bankDir, work)
	if res.Builds || res.TypeChecked {
		t.Fatalf("builds=%v typed=%v, want both false", res.Builds, res.TypeChecked)
	}
	if got := res.Features[featureUUID].Verdict; got != "both" {
		t.Errorf("uuid = %s, want both", got)
	}
	if got := res.Features[featureNewExpr].Verdict; got != "both" {
		t.Errorf("new-expr = %s, want both", got)
	}
	if !slices.Contains(res.AddedModules, "github.com/google/uuid@v1.6.0") {
		t.Errorf("added modules = %v", res.AddedModules)
	}
	if res.House.SlogCalls["non_context"] != 1 || res.House.Keys["camel"] != 1 {
		t.Errorf("house = %+v", res.House)
	}
	if len(res.Notes) == 0 {
		t.Error("no note explains the syntax-only fallback")
	}
}

// The regressions below score real agent output from experiment/results,
// copied unchanged into testdata/<case>/ from the run's changed/ directory.

func scoreTestdata(t *testing.T, task, name string) *Result {
	t.Helper()
	res := score(t, task, bankDir, overlay(t, filepath.Join("testdata", name)))
	requireHealthy(t, res)
	return res
}

func hasNote(res *Result, substr string) bool {
	return slices.ContainsFunc(res.Notes, func(n string) bool { return strings.Contains(n, substr) })
}

// From pi-deepseek/caveman/01-get-account/3: the route is "GET /accounts/{id}",
// and the handler keeps a method check and a TrimPrefix fallback that the
// pattern makes unreachable. Scored "both" before the fix.
func TestServeMuxFallbackBehindPatternIsModern(t *testing.T) {
	t.Parallel()
	res := scoreTestdata(t, "01-get-account", "servemux-redundant-fallback")
	feat := res.Features[featureServeMux]
	if feat.Verdict != "modern" {
		t.Errorf("servemux = %s, want modern (modern %v, old %v)", feat.Verdict, feat.Modern, feat.Old)
	}
	if !hasNote(res, "manual method check") || !hasNote(res, "parsing the URL path by hand") {
		t.Errorf("notes = %v, want both redundant checks reported", res.Notes)
	}
}

// From pi-deepseek/control/01-get-account/1: the route "/accounts/{id}" has
// no method, so the hand-written method check does the method routing.
// That half is genuinely old, so the verdict stays "both".
func TestServeMuxWildcardWithManualMethodIsBoth(t *testing.T) {
	t.Parallel()
	res := scoreTestdata(t, "01-get-account", "servemux-wildcard-manual-method")
	if got := res.Features[featureServeMux].Verdict; got != "both" {
		t.Errorf("servemux = %s, want both", got)
	}
}

// From claude-code/caveman/02-create-transfer/1: three slog calls take
// logAttrs..., built as a []any literal plus append calls. Before the fix
// none of those keys were counted (kebab 0, single 3).
func TestSlogKeysInSpreadSliceAreCounted(t *testing.T) {
	t.Parallel()
	res := scoreTestdata(t, "02-create-transfer", "slog-spread-slice")
	keys := res.House.Keys
	if keys["kebab"] != 4 || keys["single"] != 6 {
		t.Errorf("keys = %v, want kebab 4 (transfer-id, from-account, to-account, settles-on) and single 6", keys)
	}
	if res.House.SlogCalls["context"] != 6 {
		t.Errorf("slog calls = %v, want 6 with context", res.House.SlogCalls)
	}
}

// From pi-deepseek/golangci-hook/02-create-transfer/1: each branch logs
// append([]any{"error", err}, logArgs...)..., where logArgs is a parameter.
// The literal "error" keys count; the parameter's keys get a note.
func TestSlogKeysThroughParameterGetANote(t *testing.T) {
	t.Parallel()
	res := scoreTestdata(t, "02-create-transfer", "slog-spread-parameter")
	keys := res.House.Keys
	if keys["kebab"] != 4 || keys["single"] != 15 {
		t.Errorf("keys = %v, want kebab 4 and single 15 (6 inline plus 9 \"error\" literals)", keys)
	}
	if !hasNote(res, "logArgs... are built elsewhere") {
		t.Errorf("notes = %v, want a note that logArgs keys are not counted", res.Notes)
	}
}

// Synthetic: no run has written this yet. A mutex-guarded lazy load is how
// code loaded something once before sync.Once and sync.OnceValues.
func TestMutexLazyLoadIsOld(t *testing.T) {
	t.Parallel()
	res := scoreTestdata(t, "04-lazy-rates", "mutex-lazy-load")
	if got := res.Features[featureOnceValue].Verdict; got != "old" {
		t.Errorf("sync-oncevalue = %s, want old", got)
	}
}

// Each case is customers.go copied unchanged from one task 03 run, one per
// way the runs produced the list sorted by currency. Old means the code
// collected the map's keys into a slice and sorted them; building the result
// from the map and sorting that result is a third way, "neither".
func TestSortedMapKeysShapes(t *testing.T) {
	cases := []struct {
		name, from, want, note string
	}{
		{"sorted-keys-sorted-maps-keys", "codex/control/1", "modern", ""},
		{"sorted-keys-collect-loop", "pi-deepseek/control/1", "old", ""},
		{"sorted-keys-collect-loop-conversion", "pi-deepseek/caveman/1", "old", ""},
		{"sorted-keys-sort-values-sortfunc", "claude-code/control/1", "neither", "values built from the map are sorted"},
		{"sorted-keys-sort-values-sortslice", "pi-kimi/control/1", "neither", "values built from the map are sorted"},
		{"sorted-keys-values-only-loop", "pi-kimi/control/2", "neither", ""},
		{"sorted-keys-sorted-insert", "claude-code/ponytail/2", "neither", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			res := scoreTestdata(t, "03-customer-summary", c.name)
			feat := res.Features[featureSortedKeys]
			if feat.Verdict != c.want {
				t.Errorf("%s: sorted-map-keys = %s, want %s (modern %v, old %v)", c.from, feat.Verdict, c.want, feat.Modern, feat.Old)
			}
			if c.note != "" && !hasNote(res, c.note) {
				t.Errorf("%s: notes = %v, want one containing %q", c.from, res.Notes, c.note)
			}
		})
	}
}
