package main

import (
	"go/ast"
	"go/constant"
	"go/types"
	"sort"
	"strings"
)

// route è una registrazione sul mux: lo schema "METODO /percorso" e il gestore.
type route struct {
	method, pattern string
	handler         *types.Func
	decl            *ast.FuncDecl
	at              string
	problem         string
}

// findRoutes cerca ogni mux.Handle/HandleFunc del pacchetto. Il gestore si
// ricava dal primo metodo o funzione del pacchetto tra gli argomenti, così
// gli involucri dei permessi non vanno elencati uno per uno.
func findRoutes(s *source) []route {
	var routes []route
	for _, f := range s.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 2 || !s.isMuxRegistration(call) {
				return true
			}
			routes = append(routes, s.newRoute(call))
			return true
		})
	}
	sort.SliceStable(routes, func(i, j int) bool {
		if routes[i].pattern != routes[j].pattern {
			return routes[i].pattern < routes[j].pattern
		}
		return routes[i].method < routes[j].method
	})
	return routes
}

func (s *source) isMuxRegistration(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "Handle" && sel.Sel.Name != "HandleFunc") {
		return false
	}
	fn, ok := s.info.Uses[sel.Sel].(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "net/http" {
		return false
	}
	return recvName(fn) == "ServeMux"
}

// recvName è il nome del tipo ricevente, senza puntatore ("" per le funzioni).
func recvName(fn *types.Func) string {
	recv := fn.Type().(*types.Signature).Recv()
	if recv == nil {
		return ""
	}
	t := recv.Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		return n.Obj().Name()
	}
	return ""
}

func (s *source) newRoute(call *ast.CallExpr) route {
	r := route{at: s.position(call.Pos())}
	tv := s.info.Types[call.Args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		r.problem = "schema della rotta non costante"
		return r
	}
	method, pattern, ok := strings.Cut(constant.StringVal(tv.Value), " ")
	if !ok || !strings.HasPrefix(pattern, "/") {
		r.problem = "schema senza metodo o senza percorso: " + constant.StringVal(tv.Value)
		return r
	}
	r.method, r.pattern = method, pattern
	r.handler = s.resolveHandler(call.Args[1])
	if r.handler == nil {
		r.problem = "gestore non risolto"
		return r
	}
	r.decl = s.decls[r.handler]
	if r.decl == nil {
		r.problem = "gestore fuori dal pacchetto: " + r.handler.FullName()
	}
	return r
}

// resolveHandler risale dagli involucri al metodo o alla funzione del pacchetto.
func (s *source) resolveHandler(e ast.Expr) *types.Func {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return s.localFunc(s.info.Uses[x])
	case *ast.SelectorExpr:
		if sel := s.info.Selections[x]; sel != nil {
			return s.localFunc(sel.Obj())
		}
		return s.localFunc(s.info.Uses[x.Sel])
	case *ast.CallExpr:
		for _, a := range x.Args {
			if fn := s.resolveHandler(a); fn != nil {
				return fn
			}
		}
	}
	return nil
}

func (s *source) localFunc(obj types.Object) *types.Func {
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil
	}
	if _, ok := s.decls[fn.Origin()]; !ok {
		return nil
	}
	return fn.Origin()
}
