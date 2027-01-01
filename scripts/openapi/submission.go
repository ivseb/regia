package main

import (
	"go/ast"
	"go/types"
	"net/http"
)

// SubmitJSON restituisce il risultato di Apply se la modifica è immediata,
// oppure la proposta scritta da submitReply. Entrambi i tipi possono essere
// privati di configuration, quindi non bastano i tipi esportati al chiamante.
func (w *walker) submit(call *ast.CallExpr) {
	fn, _ := w.s.callee(call)
	cfg, _, err := w.s.externalHandler(fn)
	if err != nil {
		w.todo(call, "lettura di SubmitJSON: %v", err)
		return
	}
	if proposed := cfg.proposalType(); proposed != nil {
		w.record(call, http.StatusAccepted, proposed)
	} else {
		w.todo(call, "risposta 202 di submitReply non risolta")
	}
	kind, ok := w.s.stringValue(call.Args[3], 0)
	if !ok {
		w.todo(call, "voce di configurazione di SubmitJSON non costante")
		return
	}
	status := call.Args[6]
	entry := cfg.configurationMethod("registerSensitive")
	apply, bindings := cfg.registeredApply(entry, kind, nil, 0)
	if apply == nil {
		w.todo(call, "Apply non trovato per la voce di configurazione %q", kind)
		return
	}
	if code, ok := w.s.constInt(status); ok && code == noContent {
		w.record(call, code, nil)
		return
	}
	results := cfg.applyTypes(apply, bindings)
	if len(results) == 0 {
		w.todo(call, "risultato di Apply non risolto per la voce di configurazione %q", kind)
	}
	for _, result := range results {
		w.respond(call, status, result, nil)
	}
}

func (s *source) configurationMethod(name string) *ast.FuncDecl {
	for fn, decl := range s.decls {
		if fn.Name() == name && recvName(fn) == "Server" {
			return decl
		}
	}
	return nil
}

func (s *source) proposalType() types.Type {
	reply := s.configurationMethod("submitReply")
	if reply == nil {
		return nil
	}
	for node := range ast.Preorder(reply.Body) {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 3 {
			continue
		}
		fn, _ := s.callee(call)
		if fn != nil && qualified(fn) == sharedPath+".WriteJSON" {
			if code, ok := s.constInt(call.Args[1]); ok && code == http.StatusAccepted {
				return s.info.TypeOf(call.Args[2])
			}
		}
	}
	return nil
}

// Alcune registrazioni condividono una funzione che riceve sia Kind sia
// il salvataggio da chiamare in Apply. Le associazioni valgono per la sola
// chiamata corrente, altrimenti si mescolerebbero le risposte di voci diverse.
type submissionBindings map[types.Object]ast.Expr

func (s *source) boundArgument(e ast.Expr, bindings submissionBindings) ast.Expr {
	if id, ok := ast.Unparen(e).(*ast.Ident); ok {
		if arg := bindings[s.info.Uses[id]]; arg != nil {
			return arg
		}
	}
	return ast.Unparen(e)
}

func (s *source) registeredApply(decl *ast.FuncDecl, kind string, args submissionBindings, depth int) (*ast.FuncLit, submissionBindings) {
	if decl == nil || depth > maxDepth {
		return nil, nil
	}
	var apply *ast.FuncLit
	var bindings submissionBindings
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		// Le funzioni nel descrittore della voce si eseguono dopo la registrazione.
		if _, ok := n.(*ast.FuncLit); ok || apply != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn, _ := s.callee(call)
		if fn == nil {
			return false
		}
		if qualified(fn) == "regia/internal/engine/config.FourEyes.Register" && len(call.Args) == 1 {
			apply = s.sensitiveApply(call.Args[0], kind, args)
			bindings = args
		} else if helper := s.decls[fn]; helper != nil {
			params := fn.Signature().Params()
			child := submissionBindings{}
			for i, arg := range call.Args {
				if i < params.Len() {
					child[params.At(i)] = s.boundArgument(arg, args)
				}
			}
			apply, bindings = s.registeredApply(helper, kind, child, depth+1)
		}
		return false
	})
	return apply, bindings
}

func (s *source) sensitiveApply(e ast.Expr, kind string, args submissionBindings) *ast.FuncLit {
	entry, ok := s.boundArgument(e, args).(*ast.CompositeLit)
	if !ok {
		return nil
	}
	var key string
	var apply *ast.FuncLit
	for _, item := range entry.Elts {
		field, ok := item.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		name, ok := field.Key.(*ast.Ident)
		if !ok {
			continue
		}
		switch name.Name {
		case "Kind":
			key, _ = s.stringValue(s.boundArgument(field.Value, args), 0)
		case "Apply":
			apply, _ = s.boundArgument(field.Value, args).(*ast.FuncLit)
		}
	}
	if key == "" || key != kind {
		return nil
	}
	return apply
}

// Nel caso «return apply(...)» il risultato dichiarato è any. Si seguono
// i return della funzione ricevuta per quella voce, inclusi i risultati multipli.
func (s *source) applyTypes(apply *ast.FuncLit, args submissionBindings) []types.Type {
	w := walker{s: s}
	if len(args) == 0 {
		return w.resultTypes(apply.Body)
	}
	var results []types.Type
	ast.Inspect(apply.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			body := &ast.BlockStmt{List: []ast.Stmt{x}}
			if len(x.Results) == 1 {
				if call, ok := ast.Unparen(x.Results[0]).(*ast.CallExpr); ok {
					if callback, ok := s.boundArgument(call.Fun, args).(*ast.FuncLit); ok {
						body = callback.Body
					}
				}
			}
			for _, t := range w.resultTypes(body) {
				results = appendType(results, t)
			}
		}
		return true
	})
	return results
}
