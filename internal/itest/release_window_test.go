//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Un rilascio pianificato ha una finestra (data e ora di inizio e fine) che si legge nell'elenco, nel dettaglio e
// nel calendario; fine prima dell'inizio è rifiutata; la modifica la cambia e la toglie (devsecops/release_window.go).
func TestPlannedReleaseWindow(t *testing.T) {
	e := newAvantiEnv(t, "rpwin")
	body := map[string]any{"version": "9.1.0", "application": "SIN", "planned_for": "2026-12-17",
		"window_start": "2026-12-17T19:00:00Z", "window_end": "2026-12-17T22:00:00Z"}
	if r := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "9.0.0", "application": "SIN",
		"window_start": "2026-12-17T22:00:00Z", "window_end": "2026-12-17T19:00:00Z"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.window_order" {
		t.Fatalf("fine prima dell'inizio: %v", r)
	}
	if r := e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "9.0.1", "application": "SIN", "window_start": "2026-12-17T19:00:00Z"}, http.StatusUnprocessableEntity); r["code"] != "validation.required" {
		t.Fatalf("solo l'inizio: %v", r)
	}
	d := e.rm.do("POST", "/api/v1/devsecops/release-plans", body, http.StatusCreated)
	f := chgObj(d["scheduled_window"])
	if f["source"] != "plan" || f["start"] != "2026-12-17T19:00:00Z" || f["end"] != "2026-12-17T22:00:00Z" {
		t.Fatalf("finestra nel dettaglio: %v", d["scheduled_window"])
	}
	id := chgObj(d["plan"])["id"].(string)
	// Elenco: la riga porta la finestra.
	list := e.admin.do("GET", "/api/v1/devsecops/releases", nil, http.StatusOK)
	found := false
	for _, it := range list["items"].([]any) {
		if r := chgObj(it); r["id"] == id {
			found = chgObj(r["scheduled_window"])["start"] == "2026-12-17T19:00:00Z"
		}
	}
	if !found {
		t.Fatalf("la finestra manca nell'elenco: %v", list["items"])
	}
	// Calendario: il rilascio compare nel mese, con la finestra e il permesso di pianificare.
	cal := e.rm.do("GET", "/api/v1/changes/calendar?from=2026-12-01&to=2026-12-31", nil, http.StatusOK)
	rels, _ := cal["releases"].([]any)
	if len(rels) != 1 || chgObj(rels[0])["id"] != id || chgObj(chgObj(rels[0])["scheduled_window"])["end"] != "2026-12-17T22:00:00Z" || cal["can_plan"] != true {
		t.Fatalf("calendario: %v", cal)
	}
	if c := e.reader.do("GET", "/api/v1/changes/calendar?from=2026-12-01&to=2026-12-31", nil, http.StatusOK); c["can_plan"] != false {
		t.Fatalf("chi non ha il ruolo non può pianificare: %v", c["can_plan"])
	}
	if c := e.rm.do("GET", "/api/v1/changes/calendar?from=2027-02-01&to=2027-02-28", nil, http.StatusOK); len(c["releases"].([]any)) != 0 {
		t.Fatalf("altro mese: %v", c["releases"])
	}
	// La modifica sostituisce la finestra; vuota la toglie.
	path := "/api/v1/devsecops/release-plans/" + id
	u := e.rm.do("PUT", path, map[string]any{"version": "9.1.0", "planned_for": "2026-12-17", "window_start": "2026-12-18T20:00:00Z", "window_end": "2026-12-18T23:00:00Z"}, http.StatusOK)
	if chgObj(u["scheduled_window"])["start"] != "2026-12-18T20:00:00Z" {
		t.Fatalf("finestra modificata: %v", u["scheduled_window"])
	}
	u = e.rm.do("PUT", path, map[string]any{"version": "9.1.0", "planned_for": "2026-12-17"}, http.StatusOK)
	if u["scheduled_window"] != nil {
		t.Fatalf("finestra tolta: %v", u["scheduled_window"])
	}
}
