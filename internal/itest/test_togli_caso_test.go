package itest

import (
	"net/http"
	"testing"
)

// Togliere dal ciclo un caso messo per errore (verifica di usabilità, F2): l'interfaccia usa la rotta che
// c'era già. Si toglie finché non ha esecuzioni; il lettore non può; il caso resta nel catalogo.
func TestGestioneTestTogliCaso(t *testing.T) {
	e := newTMEnv(t, "tmtc")
	const base = "/api/v1/testing"
	qa, tester, viewer := e.qa, e.tester, e.viewer
	list := func(v any) []any { l, _ := v.([]any); return l }

	step := map[string]any{"action": "Apri", "expected": "Si apre"}
	c1 := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Caso giusto", "steps": []any{step}}, http.StatusCreated)
	c2 := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Caso sbagliato", "steps": []any{step}}, http.StatusCreated)
	cid := qa.do("POST", base+"/cycles", map[string]any{"name": "Collaudo"}, http.StatusCreated)["id"].(string)
	qa.do("POST", base+"/cycles/"+cid+"/items", map[string]any{"cases": []string{c1["key"].(string), c2["key"].(string)}, "assignee": tester.member}, http.StatusOK)
	item := func(key string) string {
		for _, it := range list(qa.do("GET", base+"/cycles/"+cid, nil, http.StatusOK)["items"]) {
			if cObj(it)["case_key"] == key {
				return cObj(it)["id"].(string)
			}
		}
		return ""
	}

	// Il lettore non toglie nulla; il caso con un'esecuzione non si toglie.
	viewer.do("DELETE", base+"/items/"+item(c2["key"].(string)), nil, http.StatusForbidden)
	tester.do("POST", base+"/items/"+item(c1["key"].(string))+"/runs", nil, http.StatusOK)
	qa.do("DELETE", base+"/items/"+item(c1["key"].(string)), nil, http.StatusUnprocessableEntity)

	// Il caso mai eseguito si toglie (anche a ciclo chiuso, come già prima).
	wrong := item(c2["key"].(string))
	qa.do("DELETE", base+"/items/"+wrong, nil, http.StatusNoContent)
	if item(c2["key"].(string)) != "" || item(c1["key"].(string)) == "" {
		t.Fatal("il caso sbagliato è ancora nel ciclo, o quello giusto è sparito")
	}
	// Il caso resta nel catalogo.
	qa.do("GET", "/api/v1/elements/"+c2["key"].(string), nil, http.StatusOK)
}
