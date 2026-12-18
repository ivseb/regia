//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Scheda dell'elemento e regole (accordatura 2, A): una richiesta con l'approvazione in attesa è in sola lettura
// (titolo, campi, dati della domanda, valutazione) finché non si ritira la richiesta di approvazione; un elemento chiuso
// non si modifica nemmeno dalla modifica in blocco. Lo spostamento di fase resta un passaggio.
func TestSchedaSolaLettura(t *testing.T) {
	e := newOndataEnv(t, "sola-lettura")

	// --- In approvazione.
	key, id := e.request("Portale fornitori", 4_000_000)
	budgetApprovato(t, id)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione", "comment": "pronta"}, http.StatusOK)
	ar := e.approvals(e.dm, key)[0]
	if ar["status"] != "pending" {
		t.Fatalf("approvazione attesa in sospeso: %v", ar)
	}
	version := func() any {
		return e.dm.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)["version"]
	}
	code := func(m map[string]any) any { return m["code"] }

	if got := e.dm.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": version(), "title": "Un altro titolo"}, http.StatusUnprocessableEntity); code(got) != "validation.element.in_approval" {
		t.Fatalf("titolo in approvazione: %v", got)
	}
	if got := e.dm.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": version(), "body_text": "Nuova descrizione"}, http.StatusUnprocessableEntity); code(got) != "validation.element.in_approval" {
		t.Fatalf("descrizione in approvazione: %v", got)
	}
	if got := e.dm.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": version(), "fields": map[string]any{"benefici_attesi": "Meno carta"}}, http.StatusUnprocessableEntity); code(got) != "validation.element.in_approval" {
		t.Fatalf("campo in approvazione: %v", got)
	}
	if got := e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"desired_date": "2027-05-01"}, http.StatusUnprocessableEntity); code(got) != "validation.element.in_approval" {
		t.Fatalf("dati della domanda in approvazione: %v", got)
	}
	if got := e.dm.do("POST", "/api/v1/demand/requests/"+id+"/evaluation", map[string]any{"version_id": "x", "values": map[string]any{}}, http.StatusUnprocessableEntity); code(got) != "validation.element.in_approval" {
		t.Fatalf("valutazione in approvazione: %v", got)
	}
	// La modifica in blocco passa dallo stesso controllo: l'elemento risulta bloccato e non cambia.
	r := e.dm.do("POST", "/api/v1/work/bulk", map[string]any{"ids": []string{key}, "commands": []any{map[string]any{"kind": "field", "field": "benefici_attesi", "raw": "Meno carta"}}}, http.StatusOK)
	if r["blocked"].(float64) != 1 || r["applied"].(float64) != 0 {
		t.Fatalf("modifica in blocco in approvazione: %v", r)
	}

	// Ritirata l'approvazione la richiesta si modifica di nuovo.
	e.pmo.do("POST", "/api/v1/approvals/requests/"+ar["id"].(string)+"/withdraw", map[string]any{"reason": "serve una correzione"}, http.StatusNoContent)
	e.dm.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": version(), "title": "Portale fornitori 2"}, http.StatusOK)
	e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"desired_date": "2027-05-01"}, http.StatusNoContent)

	// --- Chiusa (respinta).
	key2, id2 := e.request("Archivio polizze", 2_000_000)
	e.dm.do("POST", "/api/v1/elements/"+id2+"/transitions", map[string]any{"to": "Respinta", "comment": "non serve"}, http.StatusOK)
	v2 := e.dm.do("GET", "/api/v1/elements/"+id2, nil, http.StatusOK)["element"].(map[string]any)["version"]
	if got := e.dm.do("PATCH", "/api/v1/elements/"+id2, map[string]any{"version": v2, "title": "Altro"}, http.StatusUnprocessableEntity); code(got) != "validation.element.closed" {
		t.Fatalf("titolo di un elemento chiuso: %v", got)
	}
	r = e.dm.do("POST", "/api/v1/work/bulk", map[string]any{"ids": []string{key2}, "commands": []any{map[string]any{"kind": "field", "field": "benefici_attesi", "raw": "Meno carta"}}}, http.StatusOK)
	if r["blocked"].(float64) != 1 || r["applied"].(float64) != 0 {
		t.Fatalf("modifica in blocco di un elemento chiuso: %v", r)
	}
}
