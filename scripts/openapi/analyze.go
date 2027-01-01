package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
)

const (
	sharedPath  = "regia/internal/api/shared"
	maxDepth    = 4
	minSuccess  = 200
	maxSuccess  = 299
	noContent   = 204
	problemName = "Problem"
)

// todoItem è qualcosa che l'analisi non ha saputo determinare.
type todoItem struct{ at, fn, reason string }

// operation raccoglie ciò che l'analisi ricava da un gestore.
type operation struct {
	bodies    []types.Type
	responses map[int][]types.Type // un tipo nil vale «nessun contenuto»
	query     map[string]string    // nome → tipo dello schema
	errStatus map[int]bool
	todo      []todoItem
	media     map[string]bool
	upload    map[string]bool
	redirects map[int]bool
	scim      bool
}

// walker segue un gestore e le funzioni del pacchetto che esso chiama.
type walker struct {
	s           *source
	op          *operation
	handler     string
	visited     map[*ast.FuncDecl]bool
	route       route
	codes       map[types.Object][]int
	conditional map[*ast.AssignStmt]bool
}

func analyzeHandler(s *source, r route) *operation {
	decl := r.decl
	op := &operation{media: map[string]bool{}, redirects: map[int]bool{}, responses: map[int][]types.Type{}, query: map[string]string{}, errStatus: map[int]bool{}}
	w := &walker{route: r, codes: map[types.Object][]int{}, conditional: map[*ast.AssignStmt]bool{}, s: s, op: op, handler: decl.Name.Name, visited: map[*ast.FuncDecl]bool{}}
	w.walk(decl, 0)
	w.complete()
	return op
}

func (w *walker) walk(decl *ast.FuncDecl, depth int) {
	if decl.Body == nil || w.visited[decl] || depth > maxDepth {
		return
	}
	w.visited[decl] = true
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		w.collectStatus(n)
		if call, ok := n.(*ast.CallExpr); ok {
			w.call(call, depth)
		}
		return true
	})
}

func (w *walker) todo(n ast.Node, format string, args ...any) {
	w.op.todo = append(w.op.todo, todoItem{at: w.s.position(n.Pos()), fn: w.handler, reason: fmt.Sprintf(format, args...)})
}

// callee restituisce la funzione o il metodo chiamato e l'identificatore che lo nomina.
func (s *source) callee(call *ast.CallExpr) (*types.Func, *ast.Ident) {
	fun := ast.Unparen(call.Fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	var obj types.Object
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		obj, id = s.info.Uses[f], f
	case *ast.SelectorExpr:
		id = f.Sel
		if sel := s.info.Selections[f]; sel != nil {
			obj = sel.Obj()
		} else {
			obj = s.info.Uses[f.Sel]
		}
	}
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil, nil
	}
	return fn.Origin(), id
}

// qualified dà un nome come "regia/internal/api/shared.State.AiTx".
func qualified(fn *types.Func) string {
	if fn.Pkg() == nil {
		return fn.Name()
	}
	if r := recvName(fn); r != "" {
		return fn.Pkg().Path() + "." + r + "." + fn.Name()
	}
	return fn.Pkg().Path() + "." + fn.Name()
}

func (w *walker) call(call *ast.CallExpr, depth int) {
	fn, _ := w.s.callee(call)
	if fn == nil {
		return
	}
	if w.protocol(call, fn) {
		return
	}
	args := call.Args
	need := func(n int) bool { return len(args) >= n }
	switch q := qualified(fn); q {
	case sharedPath + ".WriteJSON":
		if need(3) {
			w.respond(call, args[1], w.s.info.TypeOf(args[2]), nil)
		}
	case sharedPath + ".WriteJSONCompressed":
		if need(3) {
			w.record(call, 200, w.s.info.TypeOf(args[2]))
		}
	case sharedPath + ".DecodeJSON", sharedPath + ".DecodeJSONLimit":
		if need(3) {
			w.body(call, args[2])
		}
	case "net/http.ResponseWriter.WriteHeader":
		if need(1) {
			w.respond(call, args[0], nil, nil)
		}
	case sharedPath + ".PageParams":
		w.op.query["limit"], w.op.query["offset"] = "integer", "integer"
	case sharedPath + ".SearchParams":
		w.op.query["q"], w.op.query["limit"], w.op.query["ids"] = "string", "integer", "string"
	case sharedPath + ".WriteProblem", sharedPath + ".WriteProblemParams", sharedPath + ".ProblemField":
		if need(3) {
			w.problem(args[2])
		}
	case "net/url.Values.Get", "net/url.Values.Has", "net/http.Request.FormValue":
		w.queryName(args)
	case "net/http.ResponseWriter.Write", "net/http.Error", "net/http.Redirect", "net/http.ServeContent", "net/http.ServeFile":
		w.todo(call, "scrittura diretta sulla risposta (%s)", fn.Name())
	default:
		w.other(call, fn, depth)
	}
}

// other segue le funzioni dello stesso pacchetto e segnala quelle esterne che
// ricevono il ResponseWriter senza essere scrittori d'errore noti.
func (w *walker) other(call *ast.CallExpr, fn *types.Func, depth int) {
	if w.transactionSink(call, fn) {
		return
	}
	if decl := w.s.decls[fn]; decl != nil {
		w.passStatus(call, fn)
		w.walk(decl, depth+1)
		return
	}
	if !w.passesWriter(call) {
		return
	}
	if fn.Pkg() != nil && fn.Pkg().Path() == "net/http" {
		return // il ResponseController regola le scadenze, non scrive la risposta
	}
	name := fn.Name()
	if name == "Internal" || name == "OnlySuppliers" || strings.HasSuffix(name, "Error") || strings.Contains(name, "Problem") || strings.HasPrefix(name, "Decode") {
		return
	}
	w.todo(call, "funzione esterna che riceve il ResponseWriter e non si analizza (%s)", qualified(fn))
}

// transactionSink riconosce gli aiuti nella forma di TenantJSON: ricevono il
// ResponseWriter, un parametro «status» intero e una funzione che restituisce
// (valore, errore). Il tipo della risposta è quello del valore, già istanziato
// all’uso, e non serve elencare gli aiuti uno per uno.
func (w *walker) transactionSink(call *ast.CallExpr, fn *types.Func) bool {
	params := fn.Type().(*types.Signature).Params()
	statusAt, fnAt := -1, -1
	for i := 0; i < params.Len() && i < len(call.Args); i++ {
		v := params.At(i)
		if b, ok := v.Type().(*types.Basic); ok && b.Kind() == types.Int && v.Name() == "status" {
			statusAt = i
		}
		if sig, ok := v.Type().Underlying().(*types.Signature); ok && sig.Results().Len() == 2 {
			fnAt = i
		}
	}
	if statusAt < 0 || fnAt < 0 || !w.passesWriter(call) {
		return false
	}
	sig, ok := w.s.info.TypeOf(call.Args[fnAt]).Underlying().(*types.Signature)
	if !ok {
		return false
	}
	w.respond(call, call.Args[statusAt], sig.Results().At(0).Type(), call.Args[fnAt])
	return true
}

func (w *walker) passesWriter(call *ast.CallExpr) bool {
	for _, a := range call.Args {
		if n, ok := types.Unalias(w.s.info.TypeOf(a)).(*types.Named); ok && n.Obj().Name() == "ResponseWriter" {
			return true
		}
	}
	return false
}

func (w *walker) queryName(args []ast.Expr) {
	if len(args) == 0 {
		return
	}
	tv := w.s.info.Types[args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return
	}
	name := constant.StringVal(tv.Value)
	if _, ok := w.op.query[name]; !ok {
		w.op.query[name] = "string"
	}
	if name == "limit" || name == "offset" {
		w.op.query[name] = "integer"
	}
}

func (w *walker) problem(status ast.Expr) {
	if code, ok := w.s.constInt(status); ok {
		w.op.errStatus[code] = true
	}
}

func (s *source) constInt(e ast.Expr) (int, bool) {
	tv := s.info.Types[e]
	if tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	v, ok := constant.Int64Val(tv.Value)
	return int(v), ok
}

func (w *walker) body(call *ast.CallExpr, dst ast.Expr) {
	t := w.s.info.TypeOf(dst)
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if t == nil || isLoose(t) {
		w.todo(call, "corpo della richiesta di tipo %s: non tipizzabile", typeLabel(t))
	}
	w.op.bodies = appendType(w.op.bodies, t)
}

// respond registra una risposta. Se il tipo è un'interfaccia e il valore
// nasce in una funzione letterale, i tipi si leggono dai suoi return.
func (w *walker) respond(call *ast.CallExpr, status ast.Expr, t types.Type, fn ast.Expr) {
	code, ok := w.s.constInt(status)
	if !ok {
		if id, ok := status.(*ast.Ident); ok {
			if statuses := w.codes[w.s.info.Uses[id]]; len(statuses) > 0 {
				for _, c := range statuses {
					w.respondCode(call, c, t, fn)
				}
				return
			}
		}
		w.todo(call, "stato HTTP non costante")
		return
	}
	w.respondCode(call, code, t, fn)
}

func (w *walker) respondCode(call *ast.CallExpr, code int, t types.Type, fn ast.Expr) {
	if t != nil && isInterface(t) {
		if lit, ok := ast.Unparen(fn).(*ast.FuncLit); ok && code != noContent {
			if found := w.returnTypes(lit); len(found) > 0 {
				for _, ft := range found {
					w.record(call, code, ft)
				}
				return
			}
		}
	}
	if code == noContent {
		t = nil
	}
	w.record(call, code, t)
}

func (w *walker) record(call *ast.CallExpr, code int, t types.Type) {
	if code < minSuccess || code > maxSuccess {
		return
	}
	if t != nil && isLoose(t) {
		w.todo(call, "risposta %d di tipo %s: non tipizzabile", code, typeLabel(t))
	}
	w.op.responses[code] = appendType(w.op.responses[code], t)
}

// returnTypes dà il tipo del primo valore di ogni return della funzione letterale.
func (w *walker) returnTypes(lit *ast.FuncLit) []types.Type {
	return w.resultTypes(lit.Body)
}

func (w *walker) resultTypes(body *ast.BlockStmt) []types.Type {
	var out []types.Type
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(x.Results) == 0 {
				return true
			}
			t := w.s.info.TypeOf(x.Results[0])
			if tuple, ok := t.(*types.Tuple); ok && tuple.Len() > 0 {
				t = tuple.At(0).Type()
			}
			if b, ok := t.(*types.Basic); ok && b.Kind() == types.UntypedNil {
				return true
			}
			if t != nil {
				out = appendType(out, t)
			}
		}
		return true
	})
	return out
}

func appendType(list []types.Type, t types.Type) []types.Type {
	for _, x := range list {
		if x == nil && t == nil || x != nil && t != nil && types.Identical(x, t) {
			return list
		}
	}
	return append(list, t)
}

func isInterface(t types.Type) bool {
	_, ok := t.Underlying().(*types.Interface)
	return ok
}

func typeLabel(t types.Type) string {
	if t == nil {
		return "sconosciuto"
	}
	return types.TypeString(t, func(p *types.Package) string { return p.Name() })
}
