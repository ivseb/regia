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
	case "net/http.Redirect":
		if code, ok := w.s.constInt(a[3]); ok {
			w.op.redirects[code] = true
		}
	case "net/http.Header.Set":
		if k, _ := w.s.stringValue(a[0], 0); strings.EqualFold(k, "Content-Type") {
			w.mediaType(a[1])
		}
	case "net/http.ServeContent":
		if len(w.op.media) == 0 {
			w.op.media["*/*"] = true
		}
	case apiPrefix + "grc.Download":
		w.mediaType(a[1])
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
		return false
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

// La configurazione può applicarsi subito oppure produrre una proposta ai quattro occhi.
func (w *walker) submit(call *ast.CallExpr) {
	w.respond(call, call.Args[6], types.Universe.Lookup("any").Type(), nil)
	for _, pkg := range w.s.pkg.Imports() {
		if pkg.Path() != apiPrefix+"configuration" {
			continue
		}
		if proposed := pkg.Scope().Lookup("proposedOut"); proposed != nil {
			w.record(call, http.StatusAccepted, proposed.Type())
			return
		}
	}
	w.record(call, http.StatusAccepted, types.Universe.Lookup("any").Type())
}

func (w *walker) ocr(call *ast.CallExpr) {
	if w.route.method == http.MethodDelete {
		w.record(call, http.StatusNoContent, nil)
		return
	}
	result := types.Universe.Lookup("any").Type()
	w.record(call, http.StatusOK, result)
	if w.route.method == http.MethodPost {
		w.op.upload = map[string]bool{"application/pdf": true, "image/jpeg": true, "image/png": true, "application/octet-stream": true}
		w.op.errStatus[413], w.op.errStatus[415] = true, true
		w.record(call, http.StatusAccepted, result)
	}
}

// Le funzioni passate al lettore dei cruscotti restituiscono direttamente il valore da serializzare.
func (w *walker) complete() {
	r := w.route
	if r.method == http.MethodGet {
		w.op.bodies = nil
	}
	if r.owner.pkg.Path() == apiPrefix+"discovery" && w.handler == "discoveryHTTP" {
		w.discovery()
	}
	if w.s.pkg.Path() == apiPrefix+"devsecops" && r.handler.Type().(*types.Signature).Results().Len() == 2 {
		for _, t := range w.resultTypes(r.decl.Body) {
			w.op.responses[200] = appendType(w.op.responses[200], t)
		}
	}
	if len(w.op.responses) == 0 && len(w.op.media) > 0 {
		w.op.responses[200] = nil
	}
}

func (w *walker) discovery() {
	if w.route.pattern != "/api/v1/discovery" || w.route.method != http.MethodGet {
		clear(w.op.query)
	}
	if w.route.method == http.MethodPost {
		if w.route.pattern == "/api/v1/discovery" {
			w.op.responses[200] = []types.Type{types.NewMap(types.Typ[types.String], types.Typ[types.String])}
		}
		return
	}
	name := "viewResponse"
	switch {
	case strings.Contains(w.route.pattern, "{entry}"):
		name = "historyResponse"
	case !strings.Contains(w.route.pattern, "{id}"):
		name = "indexResponse"
	}
	if obj := w.s.pkg.Scope().Lookup(name); obj != nil {
		w.op.responses[200] = []types.Type{obj.Type()}
	}
}
