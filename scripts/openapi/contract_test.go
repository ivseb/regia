package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// generated rigenera la descrizione di un'area dai sorgenti, come fa make openapi.
func generated(t *testing.T, area string, registered map[string]bool) map[string]any {
	t.Helper()
	data, rep, err := generate("../..", area)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range rep.catchAll {
		if !registered[path] {
			t.Errorf("percorso senza metodo assente dal registro o duplicato: %s", path)
		}
		delete(registered, path)
	}
	if data == nil {
		return nil
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func operations(doc map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for path, item := range doc["paths"].(map[string]any) {
		for method, op := range item.(map[string]any) {
			out[strings.ToUpper(method)+" "+path] = op.(map[string]any)
		}
	}
	return out
}

// Ogni area che registra rotte ha una descrizione che regge da sola: identificativi unici,
// riepiloghi, parametri di percorso dichiarati, errori come problemi, riferimenti che esistono.
func TestContract(t *testing.T) {
	areas, err := listAreas("../..")
	if err != nil {
		t.Fatal(err)
	}
	registered := registeredRoutes(t)
	checked, described := 0, 0
	for _, area := range areas {
		t.Run(area, func(t *testing.T) {
			checked++
			doc := generated(t, area, registered)
			if doc == nil {
				return
			}
			described++
			checkDocument(t, doc)
			checkExamples(t, area, operations(doc))
			for key, op := range operations(doc) {
				if !registered[key] {
					t.Errorf("operazione assente dal registro o duplicata: %s", key)
				}
				delete(registered, key)
				checkOutcome(t, key, op)
			}
			if area == "finance" {
				checkBudgetAsk(t, doc)
			}
		})
	}
	// Con -run TestContract/finance sono state generate solo le aree selezionate.
	if checked != len(areas) {
		return
	}
	for key := range registered {
		t.Errorf("rotta senza descrizione OpenAPI: %s", key)
	}
	if described == 0 {
		t.Fatal("nessuna area descritta")
	}
}

func checkDocument(t *testing.T, doc map[string]any) {
	t.Helper()
	ids := map[string]string{}
	for name, op := range operations(doc) {
		id, _ := op["operationId"].(string)
		if id == "" {
			t.Errorf("%s: operationId vuoto", name)
		}
		if other, dup := ids[id]; dup {
			t.Errorf("%s: operationId %s già usato da %s", name, id, other)
		}
		ids[id] = name
		if s, _ := op["summary"].(string); strings.TrimSpace(s) == "" {
			t.Errorf("%s: summary vuoto", name)
		}
		checkPathParams(t, name, op)
		checkProblemResponses(t, name, op)
	}
	checkRefs(t, doc, doc, "")
}

func checkPathParams(t *testing.T, name string, op map[string]any) {
	t.Helper()
	declared := map[string]bool{}
	params, _ := op["parameters"].([]any)
	for _, p := range params {
		param := p.(map[string]any)
		if param["in"] != "path" {
			continue
		}
		if param["required"] != true {
			t.Errorf("%s: il parametro di percorso %v non è required", name, param["name"])
		}
		declared[param["name"].(string)] = true
	}
	path := name[strings.Index(name, " ")+1:]
	for _, m := range pathParam.FindAllStringSubmatch(path, -1) {
		if !declared[m[1]] {
			t.Errorf("%s: {%s} non è dichiarato in: path", name, m[1])
		}
		delete(declared, m[1])
	}
	for extra := range declared {
		t.Errorf("%s: il parametro %s non è nel percorso", name, extra)
	}
}

func checkProblemResponses(t *testing.T, name string, op map[string]any) {
	t.Helper()
	responses := op["responses"].(map[string]any)
	if _, ok := responses["default"]; !ok {
		t.Errorf("%s: manca la risposta default", name)
	}
	for code, r := range responses {
		if code != "default" && code[0] != '4' && code[0] != '5' {
			continue
		}
		content, _ := r.(map[string]any)["content"].(map[string]any)
		if _, ok := content["application/problem+json"]; !ok {
			t.Errorf("%s: la risposta %s non ha application/problem+json", name, code)
		}
	}
}

// checkRefs verifica che ogni $ref punti a uno schema che esiste.
func checkRefs(t *testing.T, root map[string]any, v any, where string) {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		for k, item := range x {
			if s, ok := item.(string); ok && k == "$ref" {
				name := strings.TrimPrefix(s, refPrefix)
				schemas := root["components"].(map[string]any)["schemas"].(map[string]any)
				if name == "" || schemas[name] == nil {
					t.Errorf("%s: $ref senza schema: %q", where, s)
				}
				continue
			}
			checkRefs(t, root, item, fmt.Sprintf("%s/%s", where, k))
		}
	case []any:
		for i, item := range x {
			checkRefs(t, root, item, fmt.Sprintf("%s/%d", where, i))
		}
	}
}

func TestDeterministic(t *testing.T) {
	a, _, err := generate("../..", "demand")
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := generate("../..", "demand")
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("due corse danno documenti diversi")
	}
}

func TestLineDiff(t *testing.T) {
	got := lineDiff("a\nb\nc", "a\nx\nc")
	if got != "- b\n+ x" {
		t.Fatalf("differenze inattese: %q", got)
	}
}

// Il contratto del mux comprende anche prefissi senza metodo, ad esempio il sito e il trasporto MCP.
func registeredRoutes(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile("../../internal/api/testdata/routes.tsv")
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		pattern, _, _ := strings.Cut(line, "\t")
		method, path, ok := strings.Cut(pattern, " ")
		if !ok && strings.HasPrefix(pattern, "/") {
			routes[pattern] = true
		}
		if ok && method != "#" {
			routes[method+" "+normalizePattern(path)] = true
		}
	}
	return routes
}

func checkOutcome(t *testing.T, key string, op map[string]any) {
	t.Helper()
	responses := op["responses"].(map[string]any)
	for status, raw := range responses {
		if status[0] == '2' {
			return
		}
		if status == "302" || status == "303" {
			headers, _ := raw.(map[string]any)["headers"].(map[string]any)
			if headers["Location"] != nil {
				return
			}
		}
	}
	t.Errorf("%s senza risposta di successo o reindirizzamento", key)
}

func checkBudgetAsk(t *testing.T, doc map[string]any) {
	t.Helper()
	ops := operations(doc)
	send := ops["POST /api/v1/finance/budget-asks/{id}/send"]
	if send["responses"].(map[string]any)["422"] == nil {
		t.Error("manca lo stato della domanda già inviata")
	}
	schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
	required := schemas["Answered"].(map[string]any)["required"].([]any)
	if len(required) != 1 || required[0] != "note" {
		t.Errorf("la nota è l'unico dato obbligatorio per chiudere una domanda: %v", required)
	}
}
