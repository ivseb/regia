package api

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/types"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"regia/internal/api/shared"
	"regia/internal/engine"
)

func TestProblemContract(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
	s := &Server{State: &shared.State{}}
	for _, test := range []struct {
		name        string
		send        func(http.ResponseWriter)
		status      int
		code, field string
	}{
		{"validation", func(w http.ResponseWriter) { s.EngineError(w, r, engine.TooLong("title", 500, "title")) }, 422, "validation.too_long", "title"},
		{"field", func(w http.ResponseWriter) { shared.ValidationProblem(w, r, "theme", "theme") }, 422, "validation", "theme"},
		{"position", func(w http.ResponseWriter) { s.EngineError(w, r, &engine.QueryError{Pos: 0, End: 4}) }, 422, "query.invalid", "q"},
		{"webhook", func(w http.ResponseWriter) { shared.WriteWebhookResult(w, r, 401, "", nil) }, 401, "webhook.failed", ""},
		{"dynamic", func(w http.ResponseWriter) { shared.WriteJSON(w, 409, map[string]string{"value": "unexpected"}) }, 409, "internal", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			test.send(w)
			var p shared.Problem
			err := json.Unmarshal(w.Body.Bytes(), &p)
			if err != nil || w.Code != test.status || w.Header().Get("Content-Type") != "application/problem+json" || p.Code != test.code || p.Field != test.field || p.Status != test.status || p.Type != "about:blank" || p.Title == "" {
				t.Fatalf("invalid problem response: %s", w.Body)
			}
			if test.name == "validation" && p.Params["max"] != float64(500) {
				t.Fatal("missing validation parameter")
			}
			if test.name == "position" && (p.Pos == nil || *p.Pos != 0 || p.End == nil || *p.End != 4) {
				t.Fatal("missing query position")
			}
		})
	}
}

// I soli formati esterni scritti dai gestori sono OAuth e SCIM. MCP delega al
// proprio server. Le risposte 2xx possono usare il formato del contenuto.
func TestHandlerErrorFormats(t *testing.T) {
	for _, src := range apiFiles(t, os.DirFS(".")) {
		path, file := src.path, src.file
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || allowedResponseWriter(path, fn.Name.Name) {
				continue
			}
			for n := range ast.Preorder(fn.Body) {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					continue
				}
				if src.imports.unsafeResponse(call) {
					t.Errorf("%s %s: %s", path, fn.Name, types.ExprString(call))
				}
			}
		}
	}
}

func allowedResponseWriter(file, fn string) bool {
	switch file + "." + fn {
	case "problem.go.writeProblemBody", "problem.go.writeJSON", "oauth.go.oauthJSON", "scim.go.scimWrite", "events.go.WriteHeader", "middleware.go.WriteHeader",
		"shared/problem.go.writeProblemBody", "shared/problem.go.WriteProblemBody", "shared/problem.go.writeJSON", "shared/problem.go.WriteJSON",
		"shared/events.go.WriteHeader", "shared/middleware.go.WriteHeader",
		"oauth/oauth.go.oauthJSON", "oauth/oauth.go.OauthJSON", "scim/scim.go.scimWrite", "scim/scim.go.ScimWrite":
		return true
	}
	return false
}

func (imports apiImports) unsafeResponse(call *ast.CallExpr) bool {
	switch imports.name(call.Fun) {
	case "writeJSON", "WriteJSON", "shared.WriteJSON":
		switch imports.name(call.Args[1]) {
		case "200", "http.StatusOK", "http.StatusCreated", "http.StatusAccepted", "status", "res.StatusCode":
			return false
		default:
			return true
		}
	case "http.Error", "http.NotFound", "http.NotFoundHandler", "http.ServeFile", "http.ServeFileFS":
		return true
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "WriteHeader":
		switch imports.name(call.Args[0]) {
		case "http.StatusOK", "http.StatusAccepted", "http.StatusCreated", "http.StatusNoContent", "204", "statusClientClosedRequest", "StatusClientClosedRequest", "shared.StatusClientClosedRequest":
			return false
		default:
			return true
		}
	case "Set", "Add":
		return len(call.Args) > 1 && types.ExprString(call.Args[1]) == "\"application/problem+json\""
	}
	return false
}

func TestPatchFieldStates(t *testing.T) {
	for _, test := range []struct {
		body  string
		state shared.PatchState
		ok    bool
	}{
		{`{}`, shared.PatchAbsent, true}, {`{"value":null}`, shared.PatchNull, true}, {`{"value":false}`, shared.PatchValue, true},
		{`{"value":true}`, shared.PatchValue, true}, {`{"extra":1}`, shared.PatchAbsent, false},
		{`{"nested":{"extra":0}}`, shared.PatchAbsent, false}, {`null`, shared.PatchAbsent, false}, {`{}{}`, shared.PatchAbsent, false},
		{`{"value":false,"VALUE":true}`, shared.PatchAbsent, false}, {`{"value":true,"value":null}`, shared.PatchAbsent, false},
	} {
		r := httptest.NewRequest(http.MethodPatch, "/api/v1/elements/id", strings.NewReader(test.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		var in struct {
			Value  bool     `json:"value"`
			Nested struct{} `json:"nested"`
		}
		if ok := shared.DecodeJSON(w, r, &in); ok != test.ok || shared.PatchField(r, "value") != test.state {
			t.Errorf("patch: %s", test.body)
		}
		if !test.ok && (w.Code != 400 || w.Header().Get("Content-Type") != "application/problem+json") {
			t.Errorf("invalid error: %s", w.Body)
		}
	}
}

func TestUnstructuredErrorsRejected(t *testing.T) {
	for _, raw := range []string{`http.Error(w,"bad",400)`, `w.WriteHeader(404)`, `w.WriteHeader(http.StatusBadRequest)`, `writeJSON(w,http.StatusUnprocessableEntity,err)`} {
		expr, err := parser.ParseExpr(raw)
		if err != nil {
			t.Fatal(err)
		}
		if !(apiImports{"http": "net/http"}).unsafeResponse(expr.(*ast.CallExpr)) {
			t.Errorf("accepted: %s", raw)
		}
	}
}

func TestJSONDecoders(t *testing.T) {
	for _, src := range apiFiles(t, os.DirFS(".")) {
		path, file := src.path, src.file
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || allowsClientMetadata(path, fn.Name.Name) {
				continue
			}
			for n := range ast.Preorder(fn.Body) {
				if call, ok := n.(*ast.CallExpr); ok && src.imports.name(call.Fun) == "json.NewDecoder" {
					t.Errorf("%s %s: use strictjson", path, fn.Name)
				}
			}
		}
	}
}

func allowsClientMetadata(path, name string) bool {
	switch path + "." + name {
	case "oauth.go.oauthRegister", "oauth/oauth.go.oauthRegister", "oauth/oauth.go.OauthRegister":
		return true
	}
	return false
}

func TestNestedHandlerContracts(t *testing.T) {
	files := fstest.MapFS{
		"sample/shared/problem.go": {Data: []byte(`package sample
			import (
				api "regia/internal/api/shared"
				web "net/http"
				codec "encoding/json"
			)
			func WriteJSON() {
				api.WriteJSON(w,web.StatusBadRequest,err)
				web.Error(w,"bad",400)
				api.WriteJSON(w,web.StatusOK,v)
				codec.NewDecoder(body)
			}`)},
	}
	sources := apiFiles(t, files)
	if len(sources) != 1 {
		t.Fatalf("sources: %d", len(sources))
	}
	src := sources[0]
	if allowedResponseWriter(src.path, "WriteJSON") || allowsClientMetadata("sample/oauth/oauth.go", "oauthRegister") {
		t.Fatal("protocol exception outside its package")
	}
	var rejected, decoders int
	for n := range ast.Preorder(src.file) {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			continue
		}
		if src.imports.unsafeResponse(call) {
			rejected++
		}
		if src.imports.name(call.Fun) == "json.NewDecoder" {
			decoders++
		}
	}
	if rejected != 2 || decoders != 1 {
		t.Fatalf("rejected %d responses and %d decoders", rejected, decoders)
	}
}
