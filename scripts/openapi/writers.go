package main

import (
	"go/ast"
	"go/types"
	"net/http"
	"strings"
)

// Per gli allegati il tipo di contenuto è spesso dichiarato prima della scrittura.
func (w *walker) writeProtocol(call *ast.CallExpr, fn *types.Func) bool {
	a := call.Args
	switch qualified(fn) {
	case sharedPath + ".WriteProblemBody":
		w.problemBody(call)
	case sharedPath + ".WriteJSONFile":
		_, id := w.s.callee(call)
		w.record(call, http.StatusOK, w.s.info.Instances[id].TypeArgs.At(0))
	case sharedPath + ".WriteIndentedJSON":
		w.record(call, http.StatusOK, w.s.info.TypeOf(a[1]))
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
		if kind, _ := w.s.stringValue(a[1], 0); kind == "application/json" {
			w.marshaledResponse(call, a[3])
		}
	case apiPrefix + "audit.AuditFilters":
		for _, key := range []string{"action", "entity_type", "area", "entity_id", "actor", "from", "to"} {
			w.op.query[key] = "string"
		}
		w.op.errStatus[400] = true
	case apiPrefix + "portfolio.BudgetParam":
		w.op.query["budget_cents"] = "integer"
		w.op.errStatus[400] = true
	case sharedPath + ".ModuleDisabled":
		w.op.errStatus[404] = true
	case sharedPath + ".State.WithSetupCode":
		w.op.errStatus[403] = true
	case "net/http.ResponseWriter.Write":
		w.writeBytes(call)
	case "fmt.Fprint", "fmt.Fprintf", "encoding/csv.NewWriter", "html/template.Template.Execute", "io.Copy", "regia/internal/modules/knowledge.ExportPlan.Write":
		if w.passesWriter(call) {
			w.writeBytes(call)
		}
	default:
		return false
	}
	return true
}

func (w *walker) writeBytes(call *ast.CallExpr) {
	if len(w.op.media) == 0 {
		w.todo(call, "scrittura senza tipo di contenuto")
		return
	}
	if w.op.media["application/json"] && len(call.Args) == 1 {
		w.marshaledResponse(call, call.Args[0])
	}
	if len(w.op.responses) == 0 {
		w.record(call, http.StatusOK, nil)
	}
}

func (w *walker) marshaledResponse(call *ast.CallExpr, data ast.Expr) {
	values := w.marshaledTypes(data)
	if len(values) == 0 && len(w.op.media) == 1 {
		w.todo(call, "documento JSON senza tipo di risposta")
	}
	for _, t := range values {
		w.record(call, http.StatusOK, t)
	}
}

// Per i documenti scaricabili conta il valore passato al codificatore,
// anche se prima della scrittura è stato aggiunto un a capo ai byte.
func (w *walker) marshaledTypes(e ast.Expr) []types.Type {
	if call, ok := e.(*ast.CallExpr); ok {
		if id, ok := call.Fun.(*ast.Ident); ok && w.s.info.Uses[id] == types.Universe.Lookup("append") {
			e = call.Args[0]
		}
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil
	}
	var out []types.Type
	for _, rhs := range w.s.assignments(w.block, id) {
		call, ok := rhs.(*ast.CallExpr)
		if !ok {
			continue
		}
		fn, _ := w.s.callee(call)
		if fn != nil && (qualified(fn) == "encoding/json.MarshalIndent" || qualified(fn) == "encoding/json.Marshal") {
			out = appendType(out, w.s.info.TypeOf(call.Args[0]))
		}
	}
	return out
}

// Alcuni errori conservano i dati di dominio oltre ai campi comuni di Problem.
func (w *walker) problemBody(call *ast.CallExpr) {
	code, ok := w.s.constInt(call.Args[1])
	if !ok {
		w.todo(call, "stato HTTP del problema non costante")
		return
	}
	if w.op.problemBodies == nil {
		w.op.problemBodies = make(map[int][]types.Type)
	}
	w.op.errStatus[code] = true
	w.op.problemBodies[code] = appendType(w.op.problemBodies[code], w.s.info.TypeOf(call.Args[2]))
}
