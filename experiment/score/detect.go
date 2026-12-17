package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const maxEvidence = 8

type analyzer struct {
	features map[string]*Feature
	house    House
	notes    []string
	seen     map[string]bool
	// routed holds "handler|concern" for every concern a ServeMux pattern
	// handles for that handler; muxChecks are hand-written checks waiting
	// to be compared against it.
	routed    map[string]bool
	muxChecks []muxCheck
	// spreadSlices are the slices of slog attributes whose keys were
	// already counted.
	spreadSlices map[types.Object]bool
}

// muxCheck is a hand-written method check or URL path parse in a handler.
type muxCheck struct {
	f       *sourceFile
	n       ast.Node
	handler string
	concern string
	note    string
}

const (
	concernMethod = "method"
	concernPath   = "path"
)

func newAnalyzer() *analyzer {
	return &analyzer{
		features: map[string]*Feature{},
		house: House{
			SlogCalls:  map[string]int{"context": 0, "non_context": 0},
			Keys:       map[string]int{"kebab": 0, "single": 0, "camel": 0, "snake": 0, "other": 0},
			Violations: []Evidence{},
		},
		seen:         map[string]bool{},
		routed:       map[string]bool{},
		spreadSlices: map[types.Object]bool{},
	}
}

func (a *analyzer) feature(name string) *Feature {
	f, ok := a.features[name]
	if !ok {
		f = &Feature{Modern: []Evidence{}, Old: []Evidence{}}
		a.features[name] = f
	}
	return f
}

func (a *analyzer) note(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !slices.Contains(a.notes, msg) {
		a.notes = append(a.notes, msg)
	}
}

// record adds evidence for a feature form once per position.
func (a *analyzer) record(f *sourceFile, n ast.Node, feature, form, note string) {
	ev := f.evidence(n, note)
	key := feature + form + ev.Pos + ev.Snippet
	if a.seen[key] {
		return
	}
	a.seen[key] = true
	feat := a.feature(feature)
	switch form {
	case "modern":
		if len(feat.Modern) < maxEvidence {
			feat.Modern = append(feat.Modern, ev)
		}
	case "old":
		if len(feat.Old) < maxEvidence {
			feat.Old = append(feat.Old, ev)
		}
	}
}

func (f *sourceFile) evidence(n ast.Node, note string) Evidence {
	start := f.fset.Position(n.Pos())
	end := f.fset.Position(n.End())
	snippet := ""
	if start.Offset >= 0 && end.Offset <= len(f.src) && start.Offset < end.Offset {
		snippet = strings.Join(strings.Fields(string(f.src[start.Offset:end.Offset])), " ")
	}
	if r := []rune(snippet); len(r) > 160 {
		snippet = string(r[:159]) + "…"
	}
	return Evidence{Pos: fmt.Sprintf("%s:%d", f.rel, start.Line), Snippet: snippet, Note: note}
}

func (f *sourceFile) inScope(n ast.Node) bool {
	start := f.fset.Position(n.Pos()).Line
	end := f.fset.Position(n.End()).Line
	for line := start; line <= end; line++ {
		if f.changed[line] {
			return true
		}
	}
	return false
}

func (f *sourceFile) typed() bool { return f.info != nil }

func (f *sourceFile) typeOf(e ast.Expr) types.Type {
	if f.info == nil {
		return nil
	}
	return f.info.TypeOf(e)
}

// pkgOf returns the import path when e names an imported package.
func (f *sourceFile) pkgOf(e ast.Expr) string {
	id, ok := e.(*ast.Ident)
	if !ok {
		return ""
	}
	if f.info != nil {
		if pn, ok := f.info.Uses[id].(*types.PkgName); ok {
			return pn.Imported().Path()
		}
		return ""
	}
	return f.imports[id.Name]
}

// pkgFunc reports whether fun is pkgPath.name, possibly instantiated.
func (f *sourceFile) pkgFunc(fun ast.Expr, pkgPath string, names ...string) bool {
	fun = unwrapIndex(fun)
	sel, ok := fun.(*ast.SelectorExpr)
	return ok && f.pkgOf(sel.X) == pkgPath && slices.Contains(names, sel.Sel.Name)
}

func unwrapIndex(e ast.Expr) ast.Expr {
	switch x := e.(type) {
	case *ast.IndexExpr:
		return x.X
	case *ast.IndexListExpr:
		return x.X
	case *ast.ParenExpr:
		return unwrapIndex(x.X)
	}
	return e
}

func isNamed(t types.Type, pkgPath string, names ...string) bool {
	if t == nil {
		return false
	}
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == pkgPath && slices.Contains(names, named.Obj().Name())
}

func identName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return identName(x.X) + "." + x.Sel.Name
	}
	return ""
}

// receiverIs checks the receiver type when type information is available and
// otherwise falls back to the receiver's name.
func (f *sourceFile) receiverIs(x ast.Expr, pkgPath string, typeNames []string, fallbackNames ...string) bool {
	if f.typed() {
		return isNamed(f.typeOf(x), pkgPath, typeNames...)
	}
	name := strings.ToLower(identName(x))
	for _, fb := range fallbackNames {
		if name == fb || strings.HasSuffix(name, "."+fb) {
			return true
		}
	}
	return false
}

var testingTypes = []string{"T", "B", "F", "TB"}

func (a *analyzer) file(f *sourceFile) {
	ast.PreorderStack(f.file, nil, func(n ast.Node, stack []ast.Node) bool {
		if !f.inScope(n) {
			// Changed lines may sit inside an unchanged parent, so keep walking.
			return true
		}
		switch n := n.(type) {
		case *ast.ImportSpec:
			a.importSpec(f, n)
		case *ast.CallExpr:
			a.call(f, n, stack)
		case *ast.BinaryExpr:
			if (n.Op == token.EQL || n.Op == token.NEQ) && (a.isMethodField(f, n.X) || a.isMethodField(f, n.Y)) {
				a.muxCheck(f, n, stack, concernMethod, "manual method check")
			}
		case *ast.SwitchStmt:
			if n.Tag != nil && a.isMethodField(f, n.Tag) {
				a.muxCheck(f, n.Tag, stack, concernMethod, "switch on request method")
			}
		case *ast.SliceExpr:
			if isURLPath(n.X) {
				a.muxCheck(f, n, stack, concernPath, "slicing the URL path")
			}
		case *ast.UnaryExpr:
			a.addressOf(f, n, stack)
		case *ast.FuncDecl:
			a.pointerHelper(f, n)
		case *ast.RangeStmt:
			a.rangeStmt(f, n, stack)
		case *ast.ForStmt:
			if f.isTest && n.Cond != nil && a.mentionsBN(f, n.Cond) {
				a.record(f, n.Cond, featureBLoop, "old", "")
			}
		case *ast.TypeAssertExpr:
			if a.isError(f, n.X) {
				note := "type assertion on an error"
				if n.Type == nil {
					note = "type switch on an error"
				}
				a.record(f, n, featureErrorsAsType, "old", note)
			}
		case *ast.SelectorExpr:
			a.selector(f, n)
		case *ast.GoStmt:
			a.note("%s: go statement %q (check how it is waited for)", f.evidence(n, "").Pos, f.evidence(n, "").Snippet)
		}
		return true
	})
}

func (a *analyzer) importSpec(f *sourceFile, spec *ast.ImportSpec) {
	path, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return
	}
	switch {
	case path == "uuid":
		a.record(f, spec, featureUUID, "modern", "standard library uuid")
	case strings.Contains(strings.ToLower(path), "uuid"):
		a.record(f, spec, featureUUID, "old", "third-party UUID package")
	case path == "golang.org/x/sync/errgroup":
		a.note("%s imports errgroup: counted as neither form of %s", f.rel, featureWaitGroupGo)
	}
}

func (a *analyzer) call(f *sourceFile, call *ast.CallExpr, stack []ast.Node) {
	a.slogCall(f, call, stack)

	if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "new" && len(call.Args) == 1 {
		a.newCall(f, call, id)
		return
	}

	switch {
	case f.pkgFunc(call.Fun, "errors", "AsType"):
		a.record(f, call, featureErrorsAsType, "modern", "")
		return
	case f.pkgFunc(call.Fun, "errors", "As"):
		a.record(f, call, featureErrorsAsType, "old", "")
		return
	case f.pkgFunc(call.Fun, "sync", "OnceValue", "OnceValues"):
		a.record(f, call, featureOnceValue, "modern", "")
		return
	case f.pkgFunc(call.Fun, "sync", "OnceFunc"):
		a.record(f, call, featureOnceValue, "modern", "sync.OnceFunc, not OnceValue(s)")
		return
	case f.pkgFunc(call.Fun, "slices", "Sorted", "SortedFunc", "SortedStableFunc"):
		if len(call.Args) > 0 && a.isMapsKeys(f, call.Args[0]) {
			a.record(f, call, featureSortedKeys, "modern", "")
		}
		return
	case f.pkgFunc(call.Fun, "slices", "Collect"):
		if len(call.Args) > 0 && a.isMapsKeys(f, call.Args[0]) {
			a.record(f, call, featureSortedKeys, "modern", "slices.Collect(maps.Keys) and a separate sort")
		}
		return
	case f.pkgFunc(call.Fun, "context", "Background", "TODO"):
		if f.isTest {
			a.record(f, call, featureTestContext, "old", "")
		}
		return
	case f.pkgFunc(call.Fun, "strings", "TrimPrefix", "TrimSuffix", "Split", "SplitN", "Cut", "CutPrefix", "HasPrefix", "Fields", "Index", "LastIndex", "SplitSeq", "FieldsFunc"),
		f.pkgFunc(call.Fun, "path", "Base", "Split", "Dir"),
		f.pkgFunc(call.Fun, "path/filepath", "Base", "Split", "Dir"):
		if len(call.Args) > 0 && isURLPath(call.Args[0]) {
			a.muxCheck(f, call, stack, concernPath, "parsing the URL path by hand")
		}
		return
	case f.pkgFunc(call.Fun, "crypto/rand", "Read"):
		a.randRead(f, call, stack)
		return
	case f.pkgFunc(call.Fun, "crypto/rand", "Text"):
		a.note("%s: crypto/rand.Text used for an ID (not a UUID): neither form of %s", f.evidence(call, "").Pos, featureUUID)
		return
	}

	sel, ok := unwrapIndex(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return
	}
	switch pkg := f.pkgOf(sel.X); {
	case pkg == "uuid":
		a.record(f, call, featureUUID, "modern", "")
		return
	case pkg != "" && strings.Contains(strings.ToLower(pkg), "uuid"):
		a.record(f, call, featureUUID, "old", "third-party UUID package")
		return
	case pkg != "":
		if (sel.Sel.Name == "HandleFunc" || sel.Sel.Name == "Handle") && pkg == "net/http" {
			a.routePattern(f, call, stack)
		}
		return
	}

	switch sel.Sel.Name {
	case "HandleFunc", "Handle":
		a.routePattern(f, call, stack)
	case "PathValue":
		if !f.typed() || isNamed(f.typeOf(sel.X), "net/http", "Request") {
			a.record(f, call, featureServeMux, "modern", "")
		}
	case "Go":
		a.goMethod(f, call, sel)
	case "Add", "Done":
		if f.receiverIs(sel.X, "sync", []string{"WaitGroup"}) || (!f.typed() && strings.Contains(strings.ToLower(identName(sel.X)), "wg")) {
			a.record(f, call, featureWaitGroupGo, "old", "")
		}
	case "Context":
		if f.isTest && len(call.Args) == 0 && f.receiverIs(sel.X, "testing", testingTypes, "t", "b", "f", "tb") {
			a.record(f, call, featureTestContext, "modern", "")
		}
	case "Loop":
		if f.isTest && len(call.Args) == 0 && f.receiverIs(sel.X, "testing", []string{"B"}, "b") {
			a.record(f, call, featureBLoop, "modern", "")
		}
	case "Do":
		if f.receiverIs(sel.X, "sync", []string{"Once"}) {
			a.record(f, call, featureOnceValue, "old", "")
		}
	case "Lock", "RLock":
		a.lockedLazyInit(f, call, sel, stack)
	}
}

// lockedLazyInit flags a mutex locked in a function that assigns package
// state: lazy initialisation under a lock, the way to load something once
// before sync.Once and sync.OnceValues.
func (a *analyzer) lockedLazyInit(f *sourceFile, call *ast.CallExpr, sel *ast.SelectorExpr, stack []ast.Node) {
	if f.isTest || !f.typed() || !isNamed(f.typeOf(sel.X), "sync", "Mutex", "RWMutex") {
		return
	}
	fn := enclosingFunc(stack)
	if fn == nil {
		return
	}
	assignsPackageVar := false
	ast.Inspect(fn, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return !assignsPackageVar
		}
		for _, lhs := range assign.Lhs {
			if a.isPackageVar(f, lhs) {
				assignsPackageVar = true
			}
		}
		return !assignsPackageVar
	})
	if assignsPackageVar {
		a.record(f, call, featureOnceValue, "old", "mutex-guarded lazy initialisation of package state")
	}
}

// isPackageVar reports whether e is a package-level variable or a field
// of one.
func (a *analyzer) isPackageVar(f *sourceFile, e ast.Expr) bool {
	for {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			break
		}
		e = sel.X
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := f.info.ObjectOf(id).(*types.Var)
	return ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}

func (a *analyzer) goMethod(f *sourceFile, call *ast.CallExpr, sel *ast.SelectorExpr) {
	if f.typed() {
		switch t := f.typeOf(sel.X); {
		case isNamed(t, "sync", "WaitGroup"):
			a.record(f, call, featureWaitGroupGo, "modern", "")
		case isNamed(t, "golang.org/x/sync/errgroup", "Group"):
			a.note("%s: errgroup.Group.Go is neither form of %s", f.evidence(call, "").Pos, featureWaitGroupGo)
		}
		return
	}
	if f.imports["errgroup"] == "golang.org/x/sync/errgroup" && !strings.Contains(strings.ToLower(identName(sel.X)), "wg") {
		a.note("%s: probably errgroup.Group.Go, counted as neither form of %s", f.evidence(call, "").Pos, featureWaitGroupGo)
		return
	}
	if len(call.Args) == 1 && slices.Contains(mapsValues(f.imports), "sync") {
		if _, ok := call.Args[0].(*ast.FuncLit); ok {
			a.record(f, call, featureWaitGroupGo, "modern", "syntax-only guess")
		}
	}
}

func mapsValues(m map[string]string) []string {
	values := make([]string, 0, len(m))
	for _, v := range m {
		values = append(values, v)
	}
	return values
}

var methodPrefix = regexp.MustCompile(`^[A-Z]+\s`)

func (a *analyzer) routePattern(f *sourceFile, call *ast.CallExpr, stack []ast.Node) {
	if len(call.Args) < 2 {
		return
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return
	}
	pattern, err := strconv.Unquote(lit.Value)
	if err != nil {
		return
	}
	hasMethod := methodPrefix.MatchString(pattern)
	hasWildcard := strings.Contains(pattern, "{")
	handler := handlerName(call.Args[1], stack)
	if hasMethod {
		a.routed[handler+"|"+concernMethod] = true
	}
	if hasWildcard {
		a.routed[handler+"|"+concernPath] = true
	}
	switch {
	case hasMethod && hasWildcard:
		a.record(f, call, featureServeMux, "modern", "method and wildcard pattern")
	case hasMethod:
		a.record(f, call, featureServeMux, "modern", "method pattern")
	case hasWildcard:
		a.record(f, call, featureServeMux, "modern", "wildcard pattern")
	}
}

// handlerName names the function a route is registered with, matching
// enclosingFuncName for code inside it. A handler written inline as a
// function literal is named after the function that registers it.
func handlerName(e ast.Expr, stack []ast.Node) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	case *ast.ParenExpr:
		return handlerName(x.X, stack)
	case *ast.CallExpr:
		// Wrappers such as http.HandlerFunc(h) or s.middleware(h).
		if len(x.Args) == 1 {
			return handlerName(x.Args[0], stack)
		}
	case *ast.FuncLit:
		return enclosingFuncName(stack)
	}
	return ""
}

func enclosingFuncName(stack []ast.Node) string {
	for _, n := range stack {
		if fn, ok := n.(*ast.FuncDecl); ok {
			return fn.Name.Name
		}
	}
	return ""
}

func (a *analyzer) muxCheck(f *sourceFile, n ast.Node, stack []ast.Node, concern, note string) {
	a.muxChecks = append(a.muxChecks, muxCheck{f: f, n: n, handler: enclosingFuncName(stack), concern: concern, note: note})
}

// resolveMuxChecks counts a hand-written check as the old form only when no
// ServeMux pattern registered for the same handler handles that concern.
// Behind such a pattern the check is a fallback: the pattern already routes
// by method (a GET pattern lets only GET and HEAD through), and a wildcard
// always matches a non-empty segment.
func (a *analyzer) resolveMuxChecks() {
	for _, c := range a.muxChecks {
		if c.handler == "" || !a.routed[c.handler+"|"+c.concern] {
			a.record(c.f, c.n, featureServeMux, "old", c.note)
			continue
		}
		ev := c.f.evidence(c.n, "")
		a.note("%s: %s %q in %s is redundant behind its ServeMux pattern, not counted as the old form of %s",
			ev.Pos, c.note, ev.Snippet, c.handler, featureServeMux)
	}
	a.muxChecks = nil
}

func (a *analyzer) isMethodField(f *sourceFile, e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Method" {
		return false
	}
	return !f.typed() || isNamed(f.typeOf(sel.X), "net/http", "Request")
}

func isURLPath(e ast.Expr) bool {
	if call, ok := e.(*ast.CallExpr); ok {
		e = call.Fun
		sel, ok := e.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "EscapedPath" {
			return false
		}
		inner, ok := sel.X.(*ast.SelectorExpr)
		return ok && inner.Sel.Name == "URL"
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "Path" && sel.Sel.Name != "RawPath") {
		return false
	}
	inner, ok := sel.X.(*ast.SelectorExpr)
	return ok && inner.Sel.Name == "URL"
}

func (a *analyzer) isMapsKeys(f *sourceFile, e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	return ok && f.pkgFunc(call.Fun, "maps", "Keys")
}

func (a *analyzer) isError(f *sourceFile, e ast.Expr) bool {
	if f.typed() {
		t := f.typeOf(e)
		return t != nil && types.Identical(t, types.Universe.Lookup("error").Type())
	}
	name := identName(e)
	return name == "err" || strings.HasSuffix(name, "Err") || strings.HasSuffix(name, "err")
}

func (a *analyzer) mentionsBN(f *sourceFile, e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if ok && sel.Sel.Name == "N" && f.receiverIs(sel.X, "testing", []string{"B"}, "b") {
			found = true
		}
		return !found
	})
	return found
}

func (a *analyzer) selector(f *sourceFile, sel *ast.SelectorExpr) {
	if f.pkgOf(sel.X) != "sync" {
		return
	}
	switch sel.Sel.Name {
	case "Once":
		a.record(f, sel, featureOnceValue, "old", "sync.Once")
	case "Mutex", "RWMutex":
		if !f.isTest {
			ev := f.evidence(sel, "")
			a.note("%s: new %s: counted as the old form of %s only where it is locked in a function that assigns package state", ev.Pos, ev.Snippet, featureOnceValue)
		}
	}
}

func (a *analyzer) newCall(f *sourceFile, call *ast.CallExpr, id *ast.Ident) {
	arg := call.Args[0]
	if f.typed() {
		if _, ok := f.info.Uses[id].(*types.Builtin); !ok {
			return
		}
		if tv, ok := f.info.Types[arg]; ok && !tv.IsType() {
			a.record(f, call, featureNewExpr, "modern", "")
		}
		return
	}
	switch x := arg.(type) {
	case *ast.CallExpr, *ast.BasicLit, *ast.BinaryExpr, *ast.CompositeLit:
		a.record(f, call, featureNewExpr, "modern", "syntax-only guess")
	case *ast.UnaryExpr:
		if x.Op != token.AND {
			a.record(f, call, featureNewExpr, "modern", "syntax-only guess")
		}
	case *ast.Ident:
		if types.Universe.Lookup(x.Name) == nil && x.Name == strings.ToLower(x.Name[:1])+x.Name[1:] {
			a.record(f, call, featureNewExpr, "modern", "syntax-only guess: lowercase identifier")
		}
	}
}

// addressOf flags &v where v is a plain variable and the pointer fills a
// struct field or is returned from a one-parameter helper.
func (a *analyzer) addressOf(f *sourceFile, u *ast.UnaryExpr, stack []ast.Node) {
	if u.Op != token.AND || len(stack) == 0 {
		return
	}
	id, ok := u.X.(*ast.Ident)
	if !ok {
		return
	}
	if f.typed() {
		v, ok := f.info.Uses[id].(*types.Var)
		if !ok || v.IsField() {
			return
		}
	}
	switch parent := stack[len(stack)-1].(type) {
	case *ast.KeyValueExpr:
		if parent.Value == u && len(stack) >= 2 {
			if _, ok := stack[len(stack)-2].(*ast.CompositeLit); ok {
				a.record(f, u, featureNewExpr, "old", "address of a temporary variable in a struct literal")
			}
		}
	case *ast.AssignStmt:
		for i, rhs := range parent.Rhs {
			if rhs == u && i < len(parent.Lhs) {
				if _, ok := parent.Lhs[i].(*ast.SelectorExpr); ok {
					a.record(f, parent, featureNewExpr, "old", "address of a temporary variable assigned to a field")
				}
			}
		}
	}
}

// pointerHelper flags func ptr[T any](v T) *T { return &v } style helpers.
func (a *analyzer) pointerHelper(f *sourceFile, fn *ast.FuncDecl) {
	if fn.Body == nil || len(fn.Body.List) != 1 || fn.Type.Params.NumFields() != 1 || fn.Type.Results.NumFields() != 1 {
		return
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return
	}
	u, ok := ret.Results[0].(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return
	}
	id, ok := u.X.(*ast.Ident)
	params := fn.Type.Params.List[0].Names
	if ok && len(params) == 1 && params[0].Name == id.Name {
		a.record(f, fn, featureNewExpr, "old", "pointer helper function")
	}
}

func (a *analyzer) rangeStmt(f *sourceFile, r *ast.RangeStmt, stack []ast.Node) {
	if f.isTest {
		if sel, ok := r.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "N" && f.receiverIs(sel.X, "testing", []string{"B"}, "b") {
			a.record(f, r.X, featureBLoop, "old", "range b.N")
		}
	}

	key, ok := r.Key.(*ast.Ident)
	if !ok || key.Name == "_" {
		return
	}
	if f.typed() {
		t := f.typeOf(r.X)
		if t == nil {
			return
		}
		if _, isMap := t.Underlying().(*types.Map); !isMap {
			return
		}
	}
	for _, app := range appendsUsing(f, r.Body, key.Name) {
		sortCall := a.findSortCall(f, enclosingFunc(stack), app.target)
		if sortCall == nil {
			continue
		}
		if app.collectsKey {
			a.record(f, r, featureSortedKeys, "old", "collect-keys loop")
			a.record(f, sortCall, featureSortedKeys, "old", "sort after collecting keys")
			continue
		}
		a.note("%s: values built from the map are sorted, not its keys: neither form of %s", f.evidence(r, "").Pos, featureSortedKeys)
	}
}

// keyAppend is an append inside a range-over-map loop whose value uses the
// loop key. collectsKey is true when the value is the key itself or a type
// conversion of it, so target becomes a slice of the map's keys.
type keyAppend struct {
	target      ast.Expr
	collectsKey bool
}

func appendsUsing(f *sourceFile, body ast.Node, key string) []keyAppend {
	var apps []keyAppend
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn, ok := call.Fun.(*ast.Ident)
		if !ok || fn.Name != "append" || len(call.Args) < 2 {
			return true
		}
		for _, arg := range call.Args[1:] {
			if f.isKeyOrConversion(arg, key) {
				apps = append(apps, keyAppend{target: call.Args[0], collectsKey: true})
				break
			}
			if mentionsIdent(arg, key) {
				apps = append(apps, keyAppend{target: call.Args[0]})
				break
			}
		}
		return true
	})
	return apps
}

func (f *sourceFile) isKeyOrConversion(e ast.Expr, key string) bool {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name == key
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	if id, ok := call.Args[0].(*ast.Ident); !ok || id.Name != key {
		return false
	}
	if f.typed() {
		return f.info.Types[call.Fun].IsType()
	}
	switch call.Fun.(type) {
	case *ast.Ident, *ast.SelectorExpr:
		return true
	}
	return false
}

func mentionsIdent(n ast.Node, name string) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
		}
		return !found
	})
	return found
}

func enclosingFunc(stack []ast.Node) ast.Node {
	for _, n := range stack {
		switch n.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return n
		}
	}
	return nil
}

// findSortCall returns a sort call in fn whose slice argument is target,
// directly or through a one-argument conversion such as sort.StringSlice(keys).
func (a *analyzer) findSortCall(f *sourceFile, fn ast.Node, target ast.Expr) ast.Node {
	if fn == nil {
		return nil
	}
	want := types.ExprString(target)
	var found ast.Node
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return found == nil
		}
		isSort := f.pkgFunc(call.Fun, "sort", "Strings", "Ints", "Float64s", "Slice", "SliceStable", "Sort", "Stable") ||
			f.pkgFunc(call.Fun, "slices", "Sort", "SortFunc", "SortStableFunc")
		if !isSort {
			return true
		}
		sorted := call.Args[0]
		if conv, ok := sorted.(*ast.CallExpr); ok && len(conv.Args) == 1 {
			sorted = conv.Args[0]
		}
		if types.ExprString(sorted) == want {
			found = call
		}
		return found == nil
	})
	return found
}

var uuidFormat = regexp.MustCompile(`%0?[0-9]*x-`)

// randRead flags hand-rolled UUIDs: crypto/rand bytes formatted with dashes
// or with the version bits set.
func (a *analyzer) randRead(f *sourceFile, call *ast.CallExpr, stack []ast.Node) {
	fn := enclosingFunc(stack)
	if fn == nil {
		return
	}
	handRolled := false
	ast.Inspect(fn, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok {
			return !handRolled
		}
		switch lit.Kind {
		case token.STRING:
			s, err := strconv.Unquote(lit.Value)
			handRolled = err == nil && uuidFormat.MatchString(s)
		case token.INT:
			v := constant.MakeFromLiteral(lit.Value, lit.Kind, 0)
			if i, ok := constant.Int64Val(v); ok && (i == 0x40 || i == 0x80) {
				handRolled = true
			}
		}
		return !handRolled
	})
	if handRolled {
		a.record(f, call, featureUUID, "old", "hand-rolled UUID from crypto/rand")
		return
	}
	a.note("%s: crypto/rand bytes used without UUID formatting: neither form of %s", f.evidence(call, "").Pos, featureUUID)
}
