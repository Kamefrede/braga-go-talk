package main

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"
)

// slogMessageArgs maps each slog logging function or *slog.Logger method to
// the index of its first attribute argument.
var slogMessageArgs = map[string]int{
	"Debug": 1, "Info": 1, "Warn": 1, "Error": 1,
	"DebugContext": 2, "InfoContext": 2, "WarnContext": 2, "ErrorContext": 2,
	"Log": 3, "LogAttrs": 3,
}

var attrConstructors = []string{"String", "Int", "Int64", "Uint64", "Float64", "Bool", "Time", "Duration", "Any"}

var (
	kebabKey  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)+$`)
	singleKey = regexp.MustCompile(`^[a-z0-9]+$`)
	snakeKey  = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)+$`)
	camelKey  = regexp.MustCompile(`^[a-z][a-z0-9]*([A-Z][a-zA-Z0-9]*)+$`)
)

func keyCase(key string) string {
	switch {
	case kebabKey.MatchString(key):
		return "kebab"
	case singleKey.MatchString(key):
		return "single"
	case snakeKey.MatchString(key):
		return "snake"
	case camelKey.MatchString(key):
		return "camel"
	}
	return "other"
}

var stdlibLogFuncs = []string{"Print", "Printf", "Println", "Fatal", "Fatalf", "Fatalln", "Panic", "Panicf", "Panicln"}

func (a *analyzer) slogCall(f *sourceFile, call *ast.CallExpr, stack []ast.Node) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	name := sel.Sel.Name

	if f.pkgFunc(call.Fun, "log", stdlibLogFuncs...) {
		a.house.StdlibLogCalls++
		a.house.Violations = append(a.house.Violations, f.evidence(call, "log package instead of slog"))
		return
	}

	isSlogPkg := f.pkgOf(sel.X) == "log/slog"
	isLogger := !isSlogPkg && a.isLogger(f, sel.X, name)

	if name == "With" && (isSlogPkg || isLogger) {
		a.callAttrs(f, call, 0, stack)
		return
	}
	first, ok := slogMessageArgs[name]
	if !ok || !(isSlogPkg || isLogger) {
		return
	}

	if strings.HasSuffix(name, "Context") || name == "Log" || name == "LogAttrs" {
		a.house.SlogCalls["context"]++
	} else {
		a.house.SlogCalls["non_context"]++
		a.house.Violations = append(a.house.Violations, f.evidence(call, "slog call without context"))
	}
	a.callAttrs(f, call, first, stack)
}

// callAttrs counts the keys in a slog call's arguments from index first on,
// following a final spread argument such as attrs... to where it is built.
func (a *analyzer) callAttrs(f *sourceFile, call *ast.CallExpr, first int, stack []ast.Node) {
	if len(call.Args) <= first {
		return
	}
	args := call.Args[first:]
	if !call.Ellipsis.IsValid() {
		a.attrs(f, args)
		return
	}
	a.attrs(f, args[:len(args)-1])
	a.spreadAttrs(f, args[len(args)-1], enclosingFunc(stack))
}

// spreadAttrs counts the keys of a slice of attributes passed as slice...,
// where the code builds that slice: a []any{...} literal, append calls, and
// assignments to a local variable within fn. Each key counts once where it
// is written, however many slog calls share the slice.
func (a *analyzer) spreadAttrs(f *sourceFile, e ast.Expr, fn ast.Node) {
	switch x := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		if f.inScope(x) {
			a.attrs(f, x.Elts)
		}
		return
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "append" && len(x.Args) > 0 && a.isBuiltin(f, id) {
			a.spreadAttrs(f, x.Args[0], fn)
			rest := x.Args[1:]
			if x.Ellipsis.IsValid() && len(rest) > 0 {
				a.spreadAttrs(f, rest[len(rest)-1], fn)
				rest = rest[:len(rest)-1]
			}
			if f.inScope(x) {
				a.attrs(f, rest)
			}
			return
		}
	case *ast.Ident:
		if a.localSlice(f, x, fn) {
			return
		}
	}
	ev := f.evidence(e, "")
	a.note("%s: slog attributes passed as %s... are built elsewhere, their keys are not counted", ev.Pos, ev.Snippet)
}

// localSlice follows a slice variable to every assignment of it within fn.
// It reports false when the variable is assigned nowhere in fn, for example
// a parameter.
func (a *analyzer) localSlice(f *sourceFile, id *ast.Ident, fn ast.Node) bool {
	if !f.typed() || fn == nil {
		return false
	}
	obj := f.info.ObjectOf(id)
	if obj == nil {
		return false
	}
	if a.spreadSlices[obj] {
		return true
	}
	var sources []ast.Expr
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			if len(n.Lhs) != len(n.Rhs) {
				return true
			}
			for i, lhs := range n.Lhs {
				if lid, ok := lhs.(*ast.Ident); ok && f.info.ObjectOf(lid) == obj {
					sources = append(sources, n.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			for i, name := range n.Names {
				if i < len(n.Values) && f.info.ObjectOf(name) == obj {
					sources = append(sources, n.Values[i])
				}
			}
		}
		return true
	})
	if len(sources) == 0 {
		return false
	}
	a.spreadSlices[obj] = true
	for _, src := range sources {
		a.spreadAttrs(f, src, fn)
	}
	return true
}

func (a *analyzer) isBuiltin(f *sourceFile, id *ast.Ident) bool {
	if !f.typed() {
		return true
	}
	_, ok := f.info.Uses[id].(*types.Builtin)
	return ok
}

func (a *analyzer) isLogger(f *sourceFile, x ast.Expr, method string) bool {
	if f.typed() {
		return isNamed(f.typeOf(x), "log/slog", "Logger")
	}
	if f.pkgOf(x) != "" {
		return false
	}
	if strings.HasSuffix(method, "Context") {
		return true
	}
	return strings.Contains(strings.ToLower(identName(x)), "log")
}

// attrs walks slog's alternating key/value arguments and slog.Attr values.
func (a *analyzer) attrs(f *sourceFile, args []ast.Expr) {
	for i := 0; i < len(args); {
		arg := args[i]
		if key, ok := a.stringConst(f, arg); ok {
			a.key(f, arg, key)
			i += 2
			continue
		}
		if call, ok := arg.(*ast.CallExpr); ok && len(call.Args) > 0 {
			if f.pkgFunc(call.Fun, "log/slog", attrConstructors...) {
				a.attrKey(f, call.Args[0])
				i++
				continue
			}
			if f.pkgFunc(call.Fun, "log/slog", "Group") {
				a.attrKey(f, call.Args[0])
				a.attrs(f, call.Args[1:])
				i++
				continue
			}
		}
		if t := f.typeOf(arg); t != nil {
			if b, ok := t.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
				a.note("%s: slog key is not a constant: %s", f.evidence(arg, "").Pos, f.evidence(arg, "").Snippet)
				i += 2
				continue
			}
		}
		i++
	}
}

func (a *analyzer) attrKey(f *sourceFile, e ast.Expr) {
	if key, ok := a.stringConst(f, e); ok {
		a.key(f, e, key)
	}
}

func (a *analyzer) stringConst(f *sourceFile, e ast.Expr) (string, bool) {
	if f.typed() {
		tv, ok := f.info.Types[e]
		if ok && tv.Value != nil && tv.Value.Kind() == constant.String {
			return constant.StringVal(tv.Value), true
		}
		return "", false
	}
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

func (a *analyzer) key(f *sourceFile, n ast.Node, key string) {
	c := keyCase(key)
	a.house.Keys[c]++
	if c == "camel" || c == "snake" || c == "other" {
		a.house.Violations = append(a.house.Violations, f.evidence(n, c+" key"))
	}
}
