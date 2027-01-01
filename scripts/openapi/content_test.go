package main

import (
	"strings"
	"testing"
)

// I contratti irrisolti devono interrompere anche una rigenerazione completa.
// Il caso negativo usa registrazioni reali del mux e un gestore anonimo.
func TestUnresolvedContractFails(t *testing.T) {
	s, err := load("../..", "scripts/openapi/testdata/routes")
	if err != nil {
		t.Fatal(err)
	}
	_, rep, err := buildDocument(s, "routes")
	if err != nil {
		t.Fatal(err)
	}
	if err := rep.validate(); err == nil || !strings.Contains(err.Error(), "gestore non risolto") || !strings.Contains(err.Error(), "schema della rotta non costante") {
		t.Fatalf("errori di registrazione persi: %v", err)
	}
}

func TestEmptyContentFails(t *testing.T) {
	empty := map[string]any{}
	typed := map[string]any{"type": "object"}
	for _, schema := range []any{empty, map[string]any{"anyOf": []any{typed, empty}}, map[string]any{"type": "array", "items": empty}} {
		rep := &report{}
		body := map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": schema}}}
		validateContent(route{method: "POST", pattern: "/things"}, map[string]any{"requestBody": body, "responses": map[string]any{"200": body}}, rep)
		if len(rep.todo) != 2 || rep.validate() == nil {
			t.Fatalf("schema incompleto accettato: %v", schema)
		}
	}
}

func lookup(t *testing.T, root map[string]any, keys ...string) map[string]any {
	t.Helper()
	current := root
	for _, key := range keys {
		next, ok := current[key].(map[string]any)
		if !ok {
			t.Fatalf("chiave %q mancante in %s", key, strings.Join(keys, " → "))
		}
		current = next
	}
	return current
}

// Gli esempi sono letti dal documento già generato da TestContract.
// Una risposta valida ma attribuita al ramo sbagliato non deve passare.
func checkExamples(t *testing.T, area string, ops map[string]map[string]any) {
	t.Helper()
	result := func(op, status, mime string) map[string]any {
		return lookup(t, ops[op], "responses", status, "content", mime, "schema")
	}
	input := func(op, mime string) map[string]any {
		return lookup(t, ops[op], "requestBody", "content", mime, "schema")
	}
	refIs := func(schema map[string]any, name string) {
		t.Helper()
		if schema["$ref"] != refPrefix+name {
			t.Errorf("atteso %s, ottenuto %v", name, schema)
		}
	}
	count := func(schema map[string]any, n int) {
		t.Helper()
		list, _ := schema["anyOf"].([]any)
		if len(list) != n {
			t.Errorf("attese %d alternative, ottenuto %v", n, schema)
		}
	}
	const jsonType = "application/json"
	switch area {
	case "ai":
		refIs(input("POST /api/v1/ai/grc/draft", jsonType), "GRCDraftInput")
		refIs(result("POST /api/v1/ai/grc/draft", "200", jsonType), "GRCDraftResult")
		refIs(result("POST /api/v1/ai/ocr/{tenant}", "202", jsonType), "ocrAccepted")
		refIs(result("GET /api/v1/ai/ocr/{tenant}/{id}", "200", jsonType), "ocrStatus")
		result("POST /api/v1/ai/brief", "200", "text/event-stream")
		result("POST /api/v1/ai/brief", "200", jsonType)
	case "devsecops":
		count(result("GET /api/v1/devsecops/pipelines", "200", jsonType), 2)
		count(result("GET /api/v1/devsecops/renovate-config", "200", jsonType), 2)
	case "discovery":
		refIs(result("POST /api/v1/discovery", "200", jsonType), "startResponse")
		refIs(result("GET /api/v1/discovery/{id}", "200", jsonType), "viewResponse")
		count(result("POST /api/v1/discovery/{id}", "200", jsonType), 6)
		count(result("POST /api/v1/discovery/{id}/assist", "200", jsonType), 4)
		lookup(t, input("POST /api/v1/discovery/{id}/files", multipart), "properties", "file")
	case "knowledge":
		count(result("GET /api/v1/wiki/pages/{id}", "200", jsonType), 2)
	case "grc":
		count(result("GET /api/v1/grc/frameworks/{key}/export", "200", jsonType), 2)
		result("GET /api/v1/grc/frameworks/{key}/export", "200", "text/csv")
	case "scim":
		refIs(input("PATCH /scim/v2/Users/{id}", "application/scim+json"), "scimPatchInput")
		refIs(result("GET /scim/v2/Users/{id}", "default", "application/scim+json"), "scimErrorBody")
	case "oauth":
		lookup(t, input("POST /oauth/token", urlEncoded), "properties", "grant_type")
	case "sectest":
		count(input("POST /api/v1/security-tests/{ref}/findings", jsonType), 2)
	case "todo":
		for _, suffix := range []string{"", "/preview"} {
			count(input("POST /api/v1/ready-actions/{name}"+suffix, jsonType), 5)
		}
	}
}
