package main

import (
	"go/ast"
	"go/types"
	"net/http"
	"strings"
)

const apiPrefix = "regia/internal/api/"

// I protocolli con uno scrittore dedicato conservano il formato sul filo, anche quando il corpo è JSON.
func (w *walker) protocol(call *ast.CallExpr, fn *types.Func) bool {
	a := call.Args
	switch qualified(fn) {
	case apiPrefix + "scim.scimFail", apiPrefix + "oauth.oauthFail":
		w.problem(a[1])
		w.op.scim = fn.Name() == "scimFail"
		if obj := w.s.pkg.Scope().Lookup(strings.TrimSuffix(fn.Name(), "Fail") + "ErrorBody"); obj != nil {
			w.op.protocolError = obj.Type()
		} else {
			w.todo(call, "formato di errore non risolto")
		}
	case sharedPath + ".TenantRawJSON":
		_, id := w.s.callee(call)
		w.respond(call, a[5], w.s.info.Instances[id].TypeArgs.At(0), nil)
	case apiPrefix + "oauth.oauthJSON", apiPrefix + "scim.scimWrite":
		w.op.scim = fn.Name() == "scimWrite"
		w.respond(call, a[1], w.s.info.TypeOf(a[2]), nil)
	case apiPrefix + "scim.scimList":
		w.scimList(call)
	case sharedPath + ".swrCache.Serve", sharedPath + ".swrCache.ServeMode":
		w.respondCode(call, http.StatusOK, types.Universe.Lookup("any").Type(), a[len(a)-1])
	case apiPrefix + "devsecops.decodePush":
		w.body(call, a[2])
		w.op.errStatus[415] = true
	case sharedPath + ".WriteWebhookResult":
		for _, code := range []int{http.StatusOK, http.StatusAccepted} {
			w.record(call, code, w.s.info.TypeOf(a[4]))
		}
	case apiPrefix + "configuration.Server.SubmitJSON":
		w.submit(call)
	case sharedPath + ".DocumentReader.Forward":
		w.ocr(call)
	default:
		return w.writeProtocol(call, fn)
	}
	return true
}

func (w *walker) mediaType(e ast.Expr) {
	if value, ok := w.s.stringValue(e, 0); ok {
		kind, _, _ := strings.Cut(value, ";")
		w.op.media[strings.TrimSpace(kind)] = true
	}
}

func (w *walker) scimList(call *ast.CallExpr) {
	items, ok := w.s.info.TypeOf(call.Args[3]).Underlying().(*types.Slice)
	if !ok {
		return
	}
	list := w.s.pkg.Scope().Lookup("scimListResponse")
	if list == nil {
		return
	}
	t, err := types.Instantiate(nil, list.Type(), []types.Type{items.Elem()}, true)
	if err == nil {
		w.op.scim = true
		w.record(call, http.StatusOK, t)
	}
}

func (w *walker) ocr(call *ast.CallExpr) {
	w.op.errStatus[503] = true
	if w.route.method == http.MethodDelete {
		w.record(call, http.StatusNoContent, nil)
		return
	}
	name, code := "ocrStatus", http.StatusOK
	w.op.errStatus[502] = true
	if w.route.method == http.MethodPost {
		name, code = "ocrAccepted", http.StatusAccepted
		w.op.upload = map[string]bool{"application/pdf": true, "image/jpeg": true, "image/png": true, "application/octet-stream": true}
		for _, status := range []int{413, 415, 422, 429} {
			w.op.errStatus[status] = true
		}
	}
	if result := w.s.pkg.Scope().Lookup(name); result != nil {
		w.record(call, code, result.Type())
	} else {
		w.todo(call, "risposta OCR %s non risolta", name)
	}
}

// Le funzioni passate al lettore dei cruscotti restituiscono direttamente il valore da serializzare.
func (w *walker) complete() {
	r := w.route
	if r.method == http.MethodGet {
		w.op.bodies = nil
	}
	if r.owner.pkg.Path() == apiPrefix+"discovery" && w.handler == "discoveryHTTP" {
		if r.method != http.MethodGet || r.pattern != "/api/v1/discovery" {
			clear(w.op.query)
		}
	}
	if w.s.pkg.Path() == apiPrefix+"devsecops" && r.handler.Type().(*types.Signature).Results().Len() == 2 {
		for _, t := range w.resultTypes(r.decl.Body) {
			w.record(r.decl, 200, t)
		}
	}
	if len(w.op.responses) == 0 && len(w.op.media) > 0 {
		w.op.responses[200] = nil
	}
}
