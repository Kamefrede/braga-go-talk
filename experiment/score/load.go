package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

type sourceFile struct {
	rel     string
	fset    *token.FileSet
	file    *ast.File
	src     []byte
	info    *types.Info // nil when scoring syntax only
	imports map[string]string
	changed map[int]bool
	isTest  bool
}

// loadFiles parses the changed Go files of work. It type-checks the whole
// module when it compiles and falls back to syntax-only otherwise.
func loadFiles(work string, changed map[string]map[int]bool) ([]*sourceFile, bool, []string) {
	if len(changed) == 0 {
		return nil, true, nil
	}
	files, err := loadTyped(work, changed)
	if err == nil {
		return files, true, nil
	}
	notes := []string{"type checking failed, scored with syntax only (heuristics are less precise): " + err.Error()}
	files, parseNotes := loadSyntax(work, changed)
	return files, false, append(notes, parseNotes...)
}

func loadTyped(work string, changed map[string]map[int]bool) ([]*sourceFile, error) {
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedSyntax,
		Dir:   work,
		Tests: true,
		Env:   append(os.Environ(), "GOTOOLCHAIN=local", "GOWORK=off"),
	}
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, err
	}
	var errs []string
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			errs = append(errs, e.Error())
		}
	})
	if len(errs) > 0 {
		slices.Sort(errs)
		errs = slices.Compact(errs)
		return nil, fmt.Errorf("%s", strings.Join(errs[:min(len(errs), 3)], "; "))
	}

	seen := map[string]bool{}
	var files []*sourceFile
	for _, p := range pkgs {
		for _, f := range p.Syntax {
			path := p.Fset.Position(f.Pos()).Filename
			rel, err := filepath.Rel(work, path)
			if err != nil || strings.HasPrefix(rel, "..") || seen[rel] {
				continue
			}
			seen[rel] = true
			lines, ok := changed[rel]
			if !ok {
				continue
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			files = append(files, newSourceFile(rel, p.Fset, f, src, p.TypesInfo, lines))
		}
	}
	slices.SortFunc(files, func(a, b *sourceFile) int { return strings.Compare(a.rel, b.rel) })
	return files, nil
}

func loadSyntax(work string, changed map[string]map[int]bool) ([]*sourceFile, []string) {
	var notes []string
	var files []*sourceFile
	for rel, lines := range changed {
		src, err := os.ReadFile(filepath.Join(work, rel))
		if err != nil {
			notes = append(notes, fmt.Sprintf("%s: %v", rel, err))
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, rel, src, parser.ParseComments|parser.AllErrors)
		if err != nil {
			notes = append(notes, fmt.Sprintf("%s does not parse, scored what parsed: %v", rel, err))
		}
		if f == nil {
			continue
		}
		files = append(files, newSourceFile(rel, fset, f, src, nil, lines))
	}
	slices.SortFunc(files, func(a, b *sourceFile) int { return strings.Compare(a.rel, b.rel) })
	slices.Sort(notes)
	return files, notes
}

func newSourceFile(rel string, fset *token.FileSet, f *ast.File, src []byte, info *types.Info, lines map[int]bool) *sourceFile {
	imports := map[string]string{}
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		name := defaultImportName(path)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = path
	}
	return &sourceFile{
		rel:     rel,
		fset:    fset,
		file:    f,
		src:     src,
		info:    info,
		imports: imports,
		changed: lines,
		isTest:  strings.HasSuffix(rel, "_test.go"),
	}
}

// defaultImportName guesses the package name of an import path, skipping
// major-version suffixes such as /v5 and a "go." prefix as in go.uuid.
func defaultImportName(path string) string {
	elems := strings.Split(path, "/")
	name := elems[len(elems)-1]
	if len(elems) > 1 && len(name) > 1 && name[0] == 'v' && strings.Trim(name[1:], "0123456789") == "" {
		name = elems[len(elems)-2]
	}
	return strings.TrimPrefix(name, "go.")
}
