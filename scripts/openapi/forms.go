package main

import (
	"go/ast"
	"go/types"
	"strings"
)

const (
	multipart  = "multipart/form-data"
	urlEncoded = "application/x-www-form-urlencoded"
)

func stringField() map[string]any { return map[string]any{"type": "string"} }

func (op *operation) startForm(kind string) {
	if op.form == nil {
		op.form = map[string]any{}
	}
	op.formType = kind
}

// I nomi delle parti si leggono sia nello switch sullo stream multipart
// sia quando il gestore accede ai campi già raccolti.
func (w *walker) formFields(n ast.Node) {
	if w.op.formType != multipart {
		return
	}
	switch x := n.(type) {
	case *ast.SwitchStmt:
		call, ok := x.Tag.(*ast.CallExpr)
		if !ok {
			return
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "FormName" {
			return
		}
		for _, stmt := range x.Body.List {
			for _, e := range stmt.(*ast.CaseClause).List {
				w.formName(e)
			}
		}
	case *ast.IndexExpr:
		sel, ok := x.X.(*ast.SelectorExpr)
		if !ok {
			return
		}
		switch sel.Sel.Name {
		case "fields":
			w.formName(x.Index)
		case "File":
			if name, ok := w.s.stringValue(x.Index, 0); ok {
				w.op.form[name] = map[string]any{"type": "array", "items": binaryField()}
			}
		}
	}
}

func (w *walker) formName(e ast.Expr) {
	if name, ok := w.s.stringValue(e, 0); ok && name != "file" {
		w.op.form[name] = stringField()
	}
}

func binaryField() map[string]any { return map[string]any{"type": "string", "format": "binary"} }

func (w *walker) inputProtocol(call *ast.CallExpr, fn *types.Func) bool {
	if fn == nil {
		// Alcuni moduli riesportano ParsePackage come variabile funzione.
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "ParsePackage" {
			w.packageBody(call)
		}
		return false
	}
	q := qualified(fn)
	switch q {
	case "net/http.Request.FormFile", "net/http.Request.MultipartReader", "net/http.Request.ParseMultipartForm":
		w.op.startForm(multipart)
		w.op.form["file"] = binaryField()
	case "net/http.Request.FormValue":
		w.op.startForm(multipart)
		w.formName(call.Args[0])
	case "net/http.Request.ParseForm":
		w.op.startForm(urlEncoded)
	case apiPrefix + "scim.scimBody":
		_, id := w.s.callee(call)
		w.op.scimInput = true
		w.op.bodies = appendType(w.op.bodies, w.s.info.Instances[id].TypeArgs.At(0))
		return false
	case "regia/internal/platform/strictjson.Decode":
		if w.handler != "accImport" {
			return false
		}
		w.body(call, call.Args[1])
		w.op.upload = map[string]bool{"text/csv": true, "text/plain": true}
	case "encoding/json.Decoder.Decode":
		if w.handler != "oauthRegister" {
			return false
		}
		w.body(call, call.Args[0])
	case apiPrefix + "setup.setupParamsOf":
		if w.route.method != "GET" {
			w.op.optionalBody = true
			w.op.bodies = appendType(w.op.bodies, fn.Signature().Results().At(0).Type())
		}
		return false
	default:
		switch {
		case fn.Name() == "ParsePackage" && strings.HasPrefix(q, "regia/internal/modules/"):
			w.packageBody(call)
		case fn.Name() == "ImportJUnit" && w.handler == "tmJUnit":
			w.op.upload = map[string]bool{"application/xml": true, "text/xml": true}
		case fn.Name() == "HandleWebhook" && strings.HasPrefix(q, "regia/internal/modules/devsecops/"):
			w.op.eventBody = true
		default:
			return false
		}
	}
	return true
}

func (w *walker) packageBody(call *ast.CallExpr) {
	if tuple, ok := w.s.info.TypeOf(call).(*types.Tuple); ok {
		w.op.bodies = appendType(w.op.bodies, dereference(tuple.At(0).Type()))
	}
}

func requestContent(g *schemaGen, op *operation) map[string]any {
	content := mediaContent(op.upload)
	if len(op.bodies) > 0 {
		mime := "application/json"
		if op.scimInput {
			mime = "application/scim+json"
		}
		content[mime] = map[string]any{"schema": union(g, op.bodies)}
	}
	if op.formType != "" {
		schema := map[string]any{"type": "object", "properties": op.form}
		if op.form["file"] != nil {
			schema["required"] = []any{"file"}
		}
		content[op.formType] = map[string]any{"schema": schema}
	}
	if op.eventBody {
		// Il fornitore sceglie i campi dell’evento tramite un’intestazione.
		content["application/json"] = map[string]any{"schema": map[string]any{"type": "object", "additionalProperties": true}}
	}
	return content
}
