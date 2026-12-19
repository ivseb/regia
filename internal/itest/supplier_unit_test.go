//go:build devtools

package itest

import (
	"net/http"
	"testing"

	"regia/internal/api"
)

// Il fornitore è un'unità dell'albero ma si gestisce nella sua scheda: dall'organigramma non si modifica, non si
// sposta, non fa da padre e non riceve persone. La lettura dei membri resta possibile.
func TestSupplierUnitManagedOnItsPage(t *testing.T) {
	e := newChangeEnv(t, "fornunit", api.Provisioners())
	sup := e.admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Fornitore di prova"}, http.StatusCreated)["id"].(string)
	dept := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto di prova", "kind": "department"}, http.StatusCreated)["id"].(string)
	const want = "validation.finance.unit_is_supplier"
	checks := []struct {
		method, path string
		body         any
	}{
		{"PATCH", "/api/v1/org/units/" + sup, map[string]any{"name": "Rinominato"}},
		{"POST", "/api/v1/org/units", map[string]any{"name": "Sotto il fornitore", "kind": "department", "parent_id": sup}},
		{"POST", "/api/v1/org/units/" + sup + "/move", map[string]any{"parent_id": dept}},
		{"POST", "/api/v1/org/units/" + dept + "/move", map[string]any{"parent_id": sup}},
		{"PUT", "/api/v1/org/units/" + sup + "/members/" + e.admin.member, map[string]any{"role": "member"}},
	}
	for _, c := range checks {
		if got := errCode(t, e.admin, c.method, c.path, c.body, http.StatusUnprocessableEntity); got != want {
			t.Fatalf("%s %s: codice %q, atteso %q", c.method, c.path, got, want)
		}
	}
	e.admin.do("GET", "/api/v1/org/units/"+sup+"/members", nil, http.StatusOK)
}
