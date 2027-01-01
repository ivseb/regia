package main

import (
	"go/ast"
	"go/constant"
	"go/token"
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
	catchAll        bool
	owner           *source
}

// findRoutes cerca ogni mux.Handle/HandleFunc del pacchetto. Il gestore si
// ricava dal primo metodo o funzione del pacchetto tra gli argomenti, così
// gli involucri dei permessi non vanno elencati uno per uno.
func findRoutes(s *source) []route {
	var routes []route
	for _, f := range s.files {
		ranges := s.routeRanges(f)
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 2 || !s.isMuxRegistration(call) {
				return true
			}
			routes = append(routes, s.registrations(call, ranges)...)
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

// routeRanges riconosce gli alias registrati in un ciclo su un elenco letterale di percorsi.
func (s *source) routeRanges(file *ast.File) map[types.Object][]ast.Expr {
	ranges := map[types.Object][]ast.Expr{}
	ast.Inspect(file, func(n ast.Node) bool {
		loop, ok := n.(*ast.RangeStmt)
		if !ok {
			return true
		}
		lit, ok := loop.X.(*ast.CompositeLit)
		id, named := loop.Value.(*ast.Ident)
		if ok && named && loop.Tok == token.DEFINE {
			ranges[s.info.Defs[id]] = lit.Elts
		}
		return true
	})
	return ranges
}

func (s *source) registrations(call *ast.CallExpr, ranges map[types.Object][]ast.Expr) []route {
	expr := call.Args[0]
	if text, ok := s.stringValue(expr, 0); ok {
		return []route{s.newRoute(call, text)}
	}
	var key types.Object
	ast.Inspect(expr, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && ranges[s.info.Uses[id]] != nil {
			key = s.info.Uses[id]
		}
		return true
	})
	var out []route
	for _, value := range ranges[key] {
		text, ok := s.stringWith(expr, 0, key, value)
		if !ok {
			out = nil
			break
		}
		out = append(out, s.newRoute(call, text))
	}
	if len(out) == 0 {
		return []route{{at: s.position(call.Pos()), problem: "schema della rotta non costante"}}
	}
	return out
}

func (s *source) newRoute(call *ast.CallExpr, text string) route {
	r := route{at: s.position(call.Pos()), owner: s}
	method, pattern, ok := strings.Cut(text, " ")
	if !ok && strings.HasPrefix(text, "/") && !strings.ContainsAny(text, "\t\n") {
		r.pattern, r.catchAll = text, true
		return r
	}
	if !ok || !strings.HasPrefix(pattern, "/") {
		r.problem = "schema senza metodo o senza percorso: " + text
		return r
	}
	r.method, r.pattern = method, pattern
	r.handler = s.resolveHandler(call.Args[1])
	if r.handler == nil {
		r.problem = "gestore non risolto"
		return r
	}
	if r.handler.Pkg() != s.pkg {
		owner, fn, err := s.externalHandler(r.handler)
		if err != nil {
			r.problem = err.Error()
			return r
		}
		r.owner, r.handler = owner, fn
	}
	r.decl = r.owner.decls[r.handler]
	if r.decl == nil {
		r.problem = "gestore fuori dal pacchetto: " + r.handler.FullName()
	}
	return r
}

// stringValue calcola una stringa che il compilatore non considera costante ma che dal codice si
// legge senza eseguirlo: un prefisso tenuto in una variabile locale assegnata una volta sola e
// concatenato ai percorsi delle rotte.
func (s *source) stringValue(e ast.Expr, depth int) (string, bool) {
	return s.stringWith(e, depth, nil, nil)
}

func (s *source) stringWith(e ast.Expr, depth int, key types.Object, value ast.Expr) (string, bool) {
	if tv := s.info.Types[e]; tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}
	if depth > maxDepth {
		return "", false
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return "", false
		}
		left, ok := s.stringWith(x.X, depth+1, key, value)
		if !ok {
			return "", false
		}
		right, ok := s.stringWith(x.Y, depth+1, key, value)
		return left + right, ok
	case *ast.Ident:
		if key != nil && s.info.Uses[x] == key {
			return s.stringValue(value, depth+1)
		}
		if init := s.singleAssignment(s.info.Uses[x]); init != nil {
			return s.stringValue(init, depth+1)
		}
	}
	return "", false
}

// singleAssignment restituisce il valore dato a una variabile locale dichiarata con := e mai
// riassegnata; nil in ogni altro caso.
func (s *source) singleAssignment(obj types.Object) ast.Expr {
	if _, ok := obj.(*types.Var); !ok {
		return nil
	}
	if s.locals == nil {
		s.locals = s.collectLocals()
	}
	return s.locals[obj]
}

func (s *source) collectLocals() map[types.Object]ast.Expr {
	out := map[types.Object]ast.Expr{}
	changed := map[types.Object]bool{}
	for _, f := range s.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					id, ok := lhs.(*ast.Ident)
					if !ok {
						continue
					}
					if def := s.info.Defs[id]; def != nil && len(x.Lhs) == len(x.Rhs) {
						out[def] = x.Rhs[i]
					} else if use := s.info.Uses[id]; use != nil {
						changed[use] = true
					}
				}
			case *ast.IncDecStmt:
				if id, ok := x.X.(*ast.Ident); ok {
					changed[s.info.Uses[id]] = true
				}
			case *ast.UnaryExpr:
				if id, ok := x.X.(*ast.Ident); ok && x.Op == token.AND {
					changed[s.info.Uses[id]] = true
				}
			}
			return true
		})
	}
	for obj := range changed {
		delete(out, obj)
	}
	return out
}

// resolveHandler risale dagli involucri al metodo o alla funzione del pacchetto. Una fabbrica del
// pacchetto, cioè lo stesso gestore registrato su più rotte con un parametro diverso, vale come
// gestore: il suo corpo contiene quello che la rotta esegue.
func (s *source) resolveHandler(e ast.Expr) *types.Func {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return s.localFunc(s.info.Uses[x])
	case *ast.SelectorExpr:
		if sel := s.info.Selections[x]; sel != nil {
			if fn, ok := sel.Obj().(*types.Func); ok && fn.Pkg() != nil && strings.HasPrefix(fn.Pkg().Path(), "regia/internal/api/") {
				return fn.Origin()
			}
			return s.localFunc(sel.Obj())
		}
		return s.localFunc(s.info.Uses[x.Sel])
	case *ast.CallExpr:
		for _, a := range x.Args {
			if fn := s.resolveHandler(a); fn != nil {
				return fn
			}
		}
		if fn, _ := s.callee(x); fn != nil && returnsFunc(fn) && !s.takesFunc(x) {
			return s.localFunc(fn)
		}
	}
	return nil
}

// takesFunc dice se alla chiamata si passa una funzione: è un involucro attorno a un gestore
// anonimo, non una fabbrica.
func (s *source) takesFunc(call *ast.CallExpr) bool {
	for _, a := range call.Args {
		if t := s.info.Types[a].Type; t != nil {
			if _, ok := t.Underlying().(*types.Signature); ok {
				return true
			}
		}
	}
	return false
}

// returnsFunc dice se la funzione restituisce soltanto una funzione.
func returnsFunc(fn *types.Func) bool {
	res := fn.Type().(*types.Signature).Results()
	if res.Len() != 1 {
		return false
	}
	_, ok := res.At(0).Type().Underlying().(*types.Signature)
	return ok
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
