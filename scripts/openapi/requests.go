package main

import (
	"go/ast"
	"go/token"
	"go/types"
)

func dereference(t types.Type) types.Type {
	if p, ok := t.(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

func (w *walker) body(call *ast.CallExpr, dst ast.Expr) {
	t := w.bound(dereference(w.s.info.TypeOf(dst)))
	candidates := []types.Type{t}
	if typeLabel(t) == "json.RawMessage" {
		if found := w.decodedTypes(dst); len(found) > 0 {
			candidates = found
		}
	}
	for _, candidate := range candidates {
		if candidate == nil || isLoose(candidate) {
			w.todo(call, "corpo della richiesta di tipo %s: non tipizzabile", typeLabel(candidate))
		}
		w.op.bodies = appendType(w.op.bodies, candidate)
	}
}

// Un RawMessage è solo un passaggio intermedio. Contano il parser del
// formato o le destinazioni della seconda decodifica degli stessi byte.
func (w *walker) decodedTypes(dst ast.Expr) []types.Type {
	addr, ok := dst.(*ast.UnaryExpr)
	if !ok || addr.Op != token.AND {
		return nil
	}
	id, ok := addr.X.(*ast.Ident)
	if !ok {
		return nil
	}
	var out []types.Type
	ast.Inspect(w.block, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		arg, ok := call.Args[0].(*ast.Ident)
		if !ok || w.s.info.ObjectOf(arg) != w.s.info.ObjectOf(id) {
			return true
		}
		if fn, _ := w.s.callee(call); fn != nil && qualified(fn) == "regia/internal/platform/strictjson.Unmarshal" {
			out = appendType(out, dereference(w.s.info.TypeOf(call.Args[1])))
		}
		// I parser dei pacchetti di dominio sono riesportati come variabili funzione.
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			obj := w.s.info.Uses[sel.Sel]
			if obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "regia/internal/engine" && (obj.Name() == "ParseBundle" || obj.Name() == "ParseFieldsBundle") {
				if tuple, ok := w.s.info.TypeOf(call).(*types.Tuple); ok {
					out = appendType(out, dereference(tuple.At(0).Type()))
				}
			}
		}
		return true
	})
	if w.s.pkg.Path() == apiPrefix+"todo" && (w.handler == "previewReadyAction" || w.handler == "runReadyAction") {
		return w.actionInputs()
	}
	return out
}

// Il parametro generico di ciascuna registrazione è dedotto dal metodo che esegue l’azione.
func (w *walker) actionInputs() []types.Type {
	var out []types.Type
	for fn, decl := range w.s.decls {
		if fn.Name() != "readyActions" {
			continue
		}
		ast.Inspect(decl.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			constructor, id := w.s.callee(call)
			if constructor != nil && qualified(constructor) == apiPrefix+"todo.newReadyAction" {
				out = appendType(out, w.s.info.Instances[id].TypeArgs.At(0))
			}
			return true
		})
	}
	return out
}
