//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Le fasi escluse dalla graduatoria sono fasi vere: un nome che non esiste si rifiuta, invece di non escludere nulla in
// silenzio; maiuscole diverse valgono lo stesso.
func TestExcludedPhasesMustExist(t *testing.T) {
	e := newSGEnv(t, "phases")
	admin := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	const path = "/api/v1/portfolio/settings"
	r := admin.do("PUT", path, map[string]any{"excluded_phases": []string{"Bozzza"}}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.portfolio.phase_unknown" {
		t.Fatalf("fase inesistente: %v", r)
	}
	got := admin.do("PUT", path, map[string]any{"excluded_phases": []string{"bozza", "Bozza"}}, http.StatusOK)["excluded_phases"].([]any)
	if len(got) != 1 || got[0] != "Bozza" {
		t.Fatalf("fasi escluse: %v", got)
	}
}
