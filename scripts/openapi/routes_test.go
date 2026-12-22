package main

import "testing"

// Le rotte si leggono anche quando il percorso è composto con un prefisso locale e quando il
// gestore esce da una fabbrica; un prefisso riassegnato e una funzione anonima restano da
// sistemare nel codice, e il generatore lo dice invece di indovinare.
func TestFindRoutes(t *testing.T) {
	s, err := load("../..", "scripts/openapi/testdata/routes")
	if err != nil {
		t.Fatal(err)
	}
	type found struct{ handler, problem string }
	got := map[string]found{}
	for _, r := range findRoutes(s) {
		f := found{problem: r.problem}
		if r.decl != nil {
			f.handler = r.decl.Name.Name
		}
		got[r.method+" "+r.pattern] = f
	}
	want := map[string]found{
		"GET /api/v1/things":             {handler: "list"},
		"POST /api/v1/things/{id}/close": {handler: "status"},
		"GET /api/v1/things/{rest...}":   {handler: "list"},
		"PUT /api/v1/things/{rest...}":   {handler: "list"},
		" ":                              {problem: "schema della rotta non costante"},
		"GET /api/v1/inline":             {problem: "gestore non risolto"},
	}
	if len(got) != len(want) {
		t.Fatalf("rotte lette: %v", got)
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%q: letto %+v, atteso %+v", k, got[k], w)
		}
	}
}

// Due metodi sullo stesso percorso con un parametro «{nome...}» finiscono sotto la stessa voce.
func TestWildcardPathKeepsEveryMethod(t *testing.T) {
	s, err := load("../..", "scripts/openapi/testdata/routes")
	if err != nil {
		t.Fatal(err)
	}
	doc, _, err := buildDocument(s, "routes")
	if err != nil {
		t.Fatal(err)
	}
	item, _ := doc["paths"].(map[string]any)["/api/v1/things/{rest}"].(map[string]any)
	if item["get"] == nil || item["put"] == nil {
		t.Fatalf("metodi sotto il percorso: %v", item)
	}
}
