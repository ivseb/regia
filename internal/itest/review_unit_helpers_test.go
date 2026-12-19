//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// reviewUnit dà l'id dell'unità che valuta per un tipo di valutazione, dal codice dell'unità.
func reviewUnit(t *testing.T, admin *user, code string) string {
	t.Helper()
	cfg := admin.do("GET", "/api/v1/review-config", nil, http.StatusOK)
	types, _ := cfg["types"].([]any)
	for _, x := range types {
		if m, _ := x.(map[string]any); m["unit_key"] == code {
			return m["unit_id"].(string)
		}
	}
	t.Fatalf("nessun tipo di valutazione sull'unità %q", code)
	return ""
}

// setReviewLead cambia il responsabile dell'unità che valuta (si gestisce da Organizzazione).
func setReviewLead(t *testing.T, admin *user, code, member string) {
	t.Helper()
	admin.do("PATCH", "/api/v1/org/units/"+reviewUnit(t, admin, code), map[string]any{"manager_id": member}, http.StatusOK)
}

// newReviewUnit crea un team nell'albero che valuta: il responsabile è quello dell'unità, chi valuta sono i membri.
// Il responsabile si indica dopo i membri: aggiungere una persona come membro la toglie dal ruolo di responsabile.
func newReviewUnit(t *testing.T, admin *user, code, name, lead string, members ...string) string {
	t.Helper()
	id := admin.do("POST", "/api/v1/teams", map[string]any{"name": name}, http.StatusCreated)["id"].(string)
	admin.do("PATCH", "/api/v1/org/units/"+id, map[string]any{"code": code}, http.StatusOK)
	for _, m := range members {
		admin.do("PUT", "/api/v1/org/units/"+id+"/members/"+m, map[string]any{}, http.StatusOK)
	}
	if lead != "" {
		admin.do("PATCH", "/api/v1/org/units/"+id, map[string]any{"manager_id": lead}, http.StatusOK)
	}
	return id
}

// reviewUnitOfGroup dà il codice dell'unità che valuta del pacchetto di partenza, dal nome del gruppo che aveva.
func reviewUnitOfGroup(group string) []string {
	codes := map[string]string{"Sicurezza": "security", "Architetture": "architecture", "Privacy (DPO)": "privacy", "Compliance": "compliance"}
	return []string{codes[group]}
}
