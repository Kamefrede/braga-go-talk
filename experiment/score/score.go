package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/modfile"
)

type Evidence struct {
	Pos     string `json:"pos"`
	Snippet string `json:"snippet"`
	Note    string `json:"note,omitempty"`
}

type Feature struct {
	Verdict string     `json:"verdict"`
	Modern  []Evidence `json:"modern"`
	Old     []Evidence `json:"old"`
	// AddedModules is only set for the uuid feature.
	AddedModules []string `json:"added_modules,omitempty"`
}

type House struct {
	SlogCalls      map[string]int `json:"slog_calls"`
	Keys           map[string]int `json:"keys"`
	StdlibLogCalls int            `json:"stdlib_log_calls"`
	Clean          bool           `json:"clean"`
	Violations     []Evidence     `json:"violations"`
}

type Result struct {
	Task         string              `json:"task"`
	Builds       bool                `json:"builds"`
	Vets         bool                `json:"vets"`
	TestsPass    bool                `json:"tests_pass"`
	TypeChecked  bool                `json:"type_checked"`
	ChangedFiles []string            `json:"changed_files"`
	AddedModules []string            `json:"added_modules"`
	Features     map[string]*Feature `json:"features"`
	// Incidental lists features outside the task that the changes touched.
	Incidental map[string]*Feature `json:"incidental,omitempty"`
	House      House               `json:"house"`
	ToolOutput map[string]string   `json:"tool_output,omitempty"`
	Notes      []string            `json:"notes"`
}

// Score compares work against base and scores the lines that differ.
func Score(task, base, work string, timeout time.Duration) (*Result, error) {
	scored, ok := taskFeatures[task]
	if !ok {
		return nil, fmt.Errorf("unknown task %q", task)
	}
	base, err := filepath.Abs(base)
	if err != nil {
		return nil, err
	}
	work, err = filepath.Abs(work)
	if err != nil {
		return nil, err
	}
	if info, err := os.Stat(work); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("work directory %s is not readable", work)
	}

	changedFiles, changedLines, err := diffTrees(base, work)
	if err != nil {
		return nil, err
	}

	res := &Result{
		Task:         task,
		ChangedFiles: changedFiles,
		AddedModules: addedModules(base, work),
		ToolOutput:   map[string]string{},
		Notes:        []string{},
	}
	res.Builds = runGo(work, timeout, res, "build", "build", "./...")
	res.Vets = runGo(work, timeout, res, "vet", "vet", "./...")
	res.TestsPass = runGo(work, timeout, res, "test", "test", "-count=1", "./...")

	files, typed, loadNotes := loadFiles(work, changedLines)
	res.TypeChecked = typed
	res.Notes = append(res.Notes, loadNotes...)

	an := newAnalyzer()
	for _, f := range files {
		an.file(f)
	}
	an.resolveMuxChecks()
	for _, mod := range res.AddedModules {
		if strings.Contains(strings.ToLower(mod), "uuid") {
			an.feature(featureUUID).Old = append(an.feature(featureUUID).Old, Evidence{Pos: "go.mod", Snippet: "require " + mod, Note: "third-party UUID module"})
		}
	}

	res.Features = map[string]*Feature{}
	for _, name := range allFeatures {
		feat := an.feature(name)
		feat.Verdict = verdict(feat)
		if slices.Contains(scored, name) {
			res.Features[name] = feat
			continue
		}
		if feat.Verdict != "neither" {
			if res.Incidental == nil {
				res.Incidental = map[string]*Feature{}
			}
			res.Incidental[name] = feat
		}
	}
	if feat, ok := res.Features[featureUUID]; ok {
		feat.AddedModules = res.AddedModules
	}

	res.House = an.house
	res.House.Clean = res.House.SlogCalls["non_context"] == 0 && res.House.StdlibLogCalls == 0 &&
		res.House.Keys["camel"] == 0 && res.House.Keys["snake"] == 0 && res.House.Keys["other"] == 0
	res.Notes = append(res.Notes, an.notes...)
	if len(res.ToolOutput) == 0 {
		res.ToolOutput = nil
	}
	return res, nil
}

func verdict(f *Feature) string {
	switch {
	case len(f.Modern) > 0 && len(f.Old) > 0:
		return "both"
	case len(f.Modern) > 0:
		return "modern"
	case len(f.Old) > 0:
		return "old"
	}
	return "neither"
}

func runGo(dir string, timeout time.Duration, res *Result, label string, args ...string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err == nil {
		return true
	}
	if ctx.Err() != nil {
		res.Notes = append(res.Notes, fmt.Sprintf("go %s timed out after %s", label, timeout))
	}
	res.ToolOutput[label] = tail(string(out), 40)
	return false
}

func tail(s string, lines int) string {
	parts := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	return strings.Join(parts, "\n")
}

func skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" || name == "node_modules"
}

// diffTrees lists the files that differ between base and work, and for each
// Go file in work the 1-based line numbers that are new or changed.
func diffTrees(base, work string) ([]string, map[string]map[int]bool, error) {
	var changedFiles []string
	changedLines := map[string]map[int]bool{}

	err := filepath.WalkDir(work, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != work && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(work, path)
		after, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		before, err := os.ReadFile(filepath.Join(base, rel))
		switch {
		case err != nil:
			changedFiles = append(changedFiles, "A "+rel)
		case !bytes.Equal(before, after):
			changedFiles = append(changedFiles, "M "+rel)
		default:
			return nil
		}
		if strings.HasSuffix(rel, ".go") {
			if lines := changedLineSet(splitLines(before), splitLines(after)); len(lines) > 0 {
				changedLines[rel] = lines
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	err = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != base && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(base, path)
		if _, err := os.Stat(filepath.Join(work, rel)); err != nil {
			changedFiles = append(changedFiles, "D "+rel)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	slices.SortFunc(changedFiles, func(a, b string) int { return strings.Compare(a[2:], b[2:]) })
	return changedFiles, changedLines, nil
}

// splitLines normalises whitespace so that gofmt realigning a struct does
// not count as a change.
func splitLines(src []byte) []string {
	if len(src) == 0 {
		return nil
	}
	lines := strings.Split(string(src), "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	return lines
}

// changedLineSet returns the lines of after that are not part of a longest
// common subsequence with before.
func changedLineSet(before, after []string) map[int]bool {
	pre := 0
	for pre < len(before) && pre < len(after) && before[pre] == after[pre] {
		pre++
	}
	suf := 0
	for suf < len(before)-pre && suf < len(after)-pre && before[len(before)-1-suf] == after[len(after)-1-suf] {
		suf++
	}
	a := before[pre : len(before)-suf]
	b := after[pre : len(after)-suf]

	lcs := make([][]int32, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int32, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}

	changed := map[int]bool{}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			i++
		default:
			changed[pre+j+1] = true
			j++
		}
	}
	for ; j < len(b); j++ {
		changed[pre+j+1] = true
	}
	return changed
}

func addedModules(base, work string) []string {
	required := func(dir string) map[string]string {
		mods := map[string]string{}
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err != nil {
			return mods
		}
		f, err := modfile.ParseLax("go.mod", data, nil)
		if err != nil {
			return mods
		}
		for _, r := range f.Require {
			mods[r.Mod.Path] = r.Mod.Version
		}
		return mods
	}
	before, after := required(base), required(work)
	added := []string{}
	for path, version := range after {
		if _, ok := before[path]; !ok {
			added = append(added, path+"@"+version)
		}
	}
	slices.Sort(added)
	return added
}
