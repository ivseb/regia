package main

import (
	"go/ast"
	"go/types"
	"net/http"
	"strings"
)

func (w *walker) bound(t types.Type) types.Type {
	if concrete := w.bindings[t]; concrete != nil {
		return concrete
	}
	return t
}

// assignments segue l'identità della variabile anche nelle chiusure che la
// valorizzano. Di una chiamata con più risultati ci interessa il primo.
func (s *source) assignments(body *ast.BlockStmt, id *ast.Ident) []ast.Expr {
	var values []ast.Expr
	obj := s.info.ObjectOf(id)
	collect := func(i int, target *ast.Ident, rhs []ast.Expr) {
		if target == nil || s.info.ObjectOf(target) != obj || i >= len(rhs) {
			return
		}
		values = append(values, rhs[i])
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch a := n.(type) {
		case *ast.AssignStmt:
			for i, dst := range a.Lhs {
				name, _ := dst.(*ast.Ident)
				collect(i, name, a.Rhs)
			}
		case *ast.ValueSpec:
			for i, name := range a.Names {
				collect(i, name, a.Values)
			}
		}
		return true
	})
	return values
}

// Per un risultato dichiarato any si seguono i return e le assegnazioni
// locali. Un ramo non risolto conserva il suo tipo e produce una diagnostica.
func (w *walker) valueTypes(body *ast.BlockStmt, e ast.Expr, depth int) []types.Type {
	t := w.s.info.TypeOf(e)
	if tuple, ok := t.(*types.Tuple); ok && tuple.Len() > 0 {
		t = tuple.At(0).Type()
	}
	t = w.bound(t)
	if b, ok := t.(*types.Basic); ok && b.Kind() == types.UntypedNil {
		return nil
	}
	if t != nil && isInterface(t) && depth < 12 {
		switch x := ast.Unparen(e).(type) {
		case *ast.CallExpr:
			fn, _ := w.s.callee(x)
			if decl := w.s.decls[fn]; decl != nil && decl.Body != nil {
				if found := w.results(decl.Body, depth+1); len(found) > 0 {
					return found
				}
			}
		case *ast.Ident:
			var out []types.Type
			for _, rhs := range w.s.assignments(body, x) {
				if w.route.decl != nil && body == w.route.decl.Body && !w.routeValue(rhs) {
					continue
				}
				for _, candidate := range w.valueTypes(body, rhs, depth+1) {
					out = appendType(out, candidate)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	return []types.Type{t}
}

// Discovery condivide il gestore fra elenco, creazione, lettura, cronologia
// e modifica. Ogni rotta ha il risultato del proprio ramo della transazione.
func (w *walker) routeValue(rhs ast.Expr) bool {
	if w.s.pkg.Path() != apiPrefix+"discovery" || w.handler != "discoveryHTTP" {
		return true
	}
	call, ok := rhs.(*ast.CallExpr)
	if !ok {
		return true
	}
	fn, _ := w.s.callee(call)
	if fn == nil {
		return true
	}
	root := !strings.Contains(w.route.pattern, "{id}")
	read := w.route.method == http.MethodGet
	history := strings.Contains(w.route.pattern, "{entry}")
	switch fn.Name() {
	case "index":
		return root && read
	case "start":
		return root && !read
	case "history":
		return history
	case "discoveryView":
		return !root && read && !history
	case "discoveryEdit":
		return !root && !read
	}
	return true
}

func (w *walker) resultTypes(body *ast.BlockStmt) []types.Type {
	return w.results(body, 0)
}

func (w *walker) results(body *ast.BlockStmt, depth int) []types.Type {
	var out []types.Type
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(x.Results) > 0 {
				for _, t := range w.valueTypes(body, x.Results[0], depth) {
					out = appendType(out, t)
				}
			}
		}
		return true
	})
	return out
}
