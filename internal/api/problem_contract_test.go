package api

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/types"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"regia/internal/engine"
)

func TestProblemContract(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
	s := &Server{}
	for _, test := range []struct {
		name        string
		send        func(http.ResponseWriter)
		status      int
		code, field string
	}{
		{"validation", func(w http.ResponseWriter) { s.engineError(w, r, engine.TooLong("title", 500, "title")) }, 422, "validation.too_long", "title"},
		{"field", func(w http.ResponseWriter) { validationProblem(w, r, "theme", "theme") }, 422, "validation", "theme"},
		{"position", func(w http.ResponseWriter) { s.engineError(w, r, &engine.QueryError{Pos: 0, End: 4}) }, 422, "query.invalid", "q"},
		{"webhook", func(w http.ResponseWriter) { writeWebhookResult(w, r, 401, "", nil) }, 401, "webhook.failed", ""},
		{"dynamic", func(w http.ResponseWriter) { writeJSON(w, 409, map[string]string{"value": "unexpected"}) }, 409, "internal", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			test.send(w)
			var p Problem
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
	apiFiles(t, func(path string, file *ast.File) {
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
				if unsafeResponse(call) {
					t.Errorf("%s %s: %s", path, fn.Name, types.ExprString(call))
				}
			}
		}
	})
}

func allowedResponseWriter(file, fn string) bool {
	switch file + "." + fn {
	case "problem.go.writeProblemBody", "problem.go.writeJSON", "oauth.go.oauthJSON", "scim.go.scimWrite", "events.go.WriteHeader", "middleware.go.WriteHeader":
		return true
	}
	return false
}

func unsafeResponse(call *ast.CallExpr) bool {
	switch types.ExprString(call.Fun) {
	case "writeJSON":
		switch types.ExprString(call.Args[1]) {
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
		switch types.ExprString(call.Args[0]) {
		case "http.StatusOK", "http.StatusAccepted", "http.StatusCreated", "http.StatusNoContent", "204", "statusClientClosedRequest":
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
		state patchState
		ok    bool
	}{
		{`{}`, patchAbsent, true}, {`{"value":null}`, patchNull, true}, {`{"value":false}`, patchValue, true},
		{`{"value":true}`, patchValue, true}, {`{"extra":1}`, patchAbsent, false},
		{`{"nested":{"extra":0}}`, patchAbsent, false}, {`null`, patchAbsent, false}, {`{}{}`, patchAbsent, false},
		{`{"value":false,"VALUE":true}`, patchAbsent, false}, {`{"value":true,"value":null}`, patchAbsent, false},
	} {
		r := httptest.NewRequest(http.MethodPatch, "/api/v1/elements/id", strings.NewReader(test.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		var in struct {
			Value  bool     `json:"value"`
			Nested struct{} `json:"nested"`
		}
		if ok := decodeJSON(w, r, &in); ok != test.ok || patchField(r, "value") != test.state {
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
		if !unsafeResponse(expr.(*ast.CallExpr)) {
			t.Errorf("accepted: %s", raw)
		}
	}
}

func TestJSONDecoders(t *testing.T) {
	apiFiles(t, func(path string, file *ast.File) {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || path == "oauth.go" && fn.Name.Name == "oauthRegister" {
				continue
			}
			for n := range ast.Preorder(fn.Body) {
				if call, ok := n.(*ast.CallExpr); ok && types.ExprString(call.Fun) == "json.NewDecoder" {
					t.Errorf("%s %s: use strictjson", path, fn.Name)
				}
			}
		}
	})
}
