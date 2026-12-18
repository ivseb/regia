//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// «Pronto» di un caso di test vuol dire «pronto per essere eseguito»: non è una fase
// finale, il caso resta modificabile e non porta «Chiusa il». «Obsoleto» invece chiude.
func TestTestCaseReadyIsNotClosed(t *testing.T) {
	e := newTMEnv(t, "pronto")
	qa := e.qa
	const base = "/api/v1/testing"
	e.admin.do("POST", base+"/setup", nil, http.StatusOK)
	c := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Bonifico",
		"steps": []any{map[string]any{"action": "Apri", "expected": "Si apre"}}}, http.StatusCreated)
	id := c["id"].(string)
	state := func() map[string]any {
		return qa.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)
	}
	qa.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Pronto"}, http.StatusOK)
	check := func(when string) {
		t.Helper()
		el := state()
		if el["state"] != "Pronto" || el["state_category"] != "in_progress" || el["resolved_at"] != nil {
			t.Fatalf("%s: «Pronto» non deve essere una fase finale: %v / %v / %v", when, el["state"], el["state_category"], el["resolved_at"])
		}
		qa.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": el["version"], "title": "Bonifico (" + when + ")"}, http.StatusOK)
	}
	check("nuovo")

}
