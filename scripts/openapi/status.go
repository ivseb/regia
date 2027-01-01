package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// I gestori condivisi da creazione e modifica scelgono lo stato in base alla rotta.
// Quando invece la scelta dipende dai dati, entrambe le risposte sono possibili.
func (w *walker) collectStatus(n ast.Node) {
	switch x := n.(type) {
	case *ast.IfStmt:
		match, known := w.routeCondition(x.Cond)
		if !known || x.Else != nil {
			return
		}
		for _, stmt := range x.Body.List {
			if a, ok := stmt.(*ast.AssignStmt); ok {
				w.conditional[a] = match
			}
		}
	case *ast.AssignStmt:
		if len(x.Lhs) != 1 || len(x.Rhs) != 1 {
			return
		}
		id, ok := x.Lhs[0].(*ast.Ident)
		code, constant := w.s.constInt(x.Rhs[0])
		if !ok || !constant {
			return
		}
		key := w.s.info.ObjectOf(id)
		if match, known := w.conditional[x]; known {
			if match {
				w.codes[key] = []int{code}
			}
			return
		}
		w.codes[key] = append(w.codes[key], code)
	}
}

func (w *walker) routeCondition(e ast.Expr) (bool, bool) {
	cmp, ok := e.(*ast.BinaryExpr)
	if !ok || cmp.Op != token.EQL {
		return false, false
	}
	value, ok := w.s.stringValue(cmp.Y, 0)
	if !ok {
		return false, false
	}
	left := cmp.X
	if id, ok := left.(*ast.Ident); ok {
		left = w.s.singleAssignment(w.s.info.Uses[id])
	}
	if field, ok := left.(*ast.SelectorExpr); ok && field.Sel.Name == "Method" {
		return w.route.method == value, true
	}
	call, ok := left.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 || value != "" {
		return false, false
	}
	fn, _ := w.s.callee(call)
	if fn == nil || qualified(fn) != "net/http.Request.PathValue" {
		return false, false
	}
	key, ok := w.s.stringValue(call.Args[0], 0)
	return !strings.Contains(w.route.pattern, "{"+key+"}"), ok
}

// Un aiuto può ricevere lo stato scelto dal gestore che lo chiama.
func (w *walker) passStatus(call *ast.CallExpr, fn *types.Func) {
	params := fn.Type().(*types.Signature).Params()
	for i, a := range call.Args {
		if i >= params.Len() {
			break
		}
		param := params.At(i)
		if code, ok := w.s.constInt(a); ok && param.Name() == "status" {
			w.codes[param] = []int{code}
		}
	}
}
