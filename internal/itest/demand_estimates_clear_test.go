//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Le stime della richiesta si svuotano: prima un campo cancellato restava com'era, senza dirlo. Un
// numero che manca dalla modifica resta; «clear» lo toglie. Dove il processo chiede la stima per una fase
// già raggiunta (il controllo «stima» verso la Prioritizzazione) non si toglie: il rifiuto dice perché e che
// cosa fare, la scheda lo annuncia prima (needed), e l'amministratore lo fa lo stesso d'ufficio. Con i
// blocchi per fase, svuotare vale come modificare.
func TestRequestEstimatesAreCleared(t *testing.T) {
	e := newOndataEnv(t, "stimesvuota")
	r := e.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Archivio digitale", "sponsor_id": e.sponsor.member}, http.StatusCreated)
	key, id := r["key"].(string), r["id"].(string)
	for _, to := range []string{"Inviata", "Triage", "Valutazione"} {
		e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	patch := func(u *user, body map[string]any, want int) map[string]any {
		t.Helper()
		return u.do("PATCH", "/api/v1/demand/requests/"+id, body, want)
	}
	demandOf := func() map[string]any {
		t.Helper()
		return e.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["demand"].(map[string]any)
	}
	needed := func() map[string]any {
		t.Helper()
		n, _ := demandOf()["needed"].(map[string]any)
		return n
	}
	patch(e.dm, map[string]any{"estimate_low_cents": 2_000_000, "estimate_high_cents": 4_000_000, "estimate_effort_days": 30}, http.StatusNoContent)

	// Una modifica che non cita le stime le lascia.
	patch(e.dm, map[string]any{"driver": "risk"}, http.StatusNoContent)
	if d := demandOf(); d["estimate_low_cents"] != float64(2_000_000) || d["estimate_high_cents"] != float64(4_000_000) || d["estimate_effort_days"] != float64(30) {
		t.Fatalf("stime dopo una modifica che non le cita: %v", d)
	}
	// In Valutazione nessun controllo le ha ancora chieste: si svuotano tutte.
	if n := needed(); len(n) != 0 {
		t.Fatalf("in Valutazione nessuna stima è necessaria: %v", n)
	}
	// Lo zero aggiorna la stima, null la svuota e il campo assente resta invariato.
	patch(e.dm, map[string]any{"estimate_low_cents": 0, "estimate_effort_days": nil}, http.StatusNoContent)
	if d := demandOf(); d["estimate_low_cents"] != float64(0) || d["estimate_effort_days"] != nil || d["estimate_high_cents"] != float64(4_000_000) {
		t.Fatal("patch states")
	}
	if out := patch(e.dm, map[string]any{"estimate_low_cents": nil, "clear": []string{"estimate_low_cents"}}, http.StatusUnprocessableEntity); out["field"] != "clear" {
		t.Fatal("duplicate clear")
	}
	patch(e.dm, map[string]any{"estimate_low_cents": nil, "estimate_high_cents": nil}, http.StatusNoContent)
	if d := demandOf(); d["estimate_low_cents"] != nil || d["estimate_high_cents"] != nil {
		t.Fatal("null estimates")
	}
	patch(e.dm, map[string]any{"estimate_low_cents": 2_000_000, "estimate_high_cents": 4_000_000, "estimate_effort_days": 30}, http.StatusNoContent)
	patch(e.dm, map[string]any{"clear": []string{"estimate_low_cents", "estimate_effort_days"}}, http.StatusNoContent)
	if d := demandOf(); d["estimate_low_cents"] != nil || d["estimate_effort_days"] != nil || d["estimate_high_cents"] != float64(4_000_000) {
		t.Fatalf("stima minima e giornate non svuotate: %v", d)
	}
	patch(e.dm, map[string]any{"clear": []string{"estimate_high_cents"}}, http.StatusNoContent)
	if d := demandOf(); d["estimate_high_cents"] != nil {
		t.Fatalf("stima massima non svuotata in Valutazione: %v", d)
	}
	// Svuotare ciò che è già vuoto non è un errore; un nome sconosciuto o scrivere e svuotare insieme sì.
	patch(e.dm, map[string]any{"clear": []string{"estimate_high_cents"}}, http.StatusNoContent)
	patch(e.dm, map[string]any{"clear": []string{"currency"}}, http.StatusUnprocessableEntity)
	patch(e.dm, map[string]any{"estimate_high_cents": 1, "clear": []string{"estimate_high_cents"}}, http.StatusUnprocessableEntity)

	// Con la stima la richiesta passa in Prioritizzazione: da lì la stima massima serve al processo.
	patch(e.dm, map[string]any{"estimate_low_cents": 2_000_000, "estimate_high_cents": 4_000_000, "estimate_effort_days": 30}, http.StatusNoContent)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Prioritizzazione"}, http.StatusOK)
	n := needed()
	if max, _ := n["estimate_max"].(map[string]any); len(n) != 1 || max["since"] != "Prioritizzazione" || max["until"] != "Valutazione" || max["phase"] != "Prioritizzazione" {
		t.Fatalf("stime necessarie in Prioritizzazione: %v", n)
	}
	got := patch(e.dm, map[string]any{"clear": []string{"estimate_high_cents"}}, http.StatusUnprocessableEntity)
	if got["code"] != "validation.needed_by_phase" || got["field"] != "estimate_max" || params(got)["until"] != "Valutazione" ||
		params(got)["since"] != "Prioritizzazione" || params(got)["remedy"] != "correct_phase" || params(got)["key"] != key {
		t.Fatalf("stima massima svuotata in Prioritizzazione: %v", got)
	}
	// Si cambia; minima e giornate, che nessun controllo chiede, si svuotano ancora.
	patch(e.dm, map[string]any{"estimate_high_cents": 5_000_000, "clear": []string{"estimate_low_cents", "estimate_effort_days"}}, http.StatusNoContent)
	if d := demandOf(); d["estimate_high_cents"] != float64(5_000_000) || d["estimate_low_cents"] != nil || d["estimate_effort_days"] != nil {
		t.Fatalf("stima cambiata in Prioritizzazione: %v", d)
	}
	// L'amministratore la toglie lo stesso, d'ufficio e con il motivo: resta nella storia.
	if a := e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["demand"].(map[string]any)["needed"].(map[string]any)["estimate_max"].(map[string]any); a["by_admin"] != true {
		t.Fatalf("stima necessaria vista dall'amministratore: %v", a)
	}
	before := auditCount(t, e, "admin.by_admin")
	if got := patch(e.admin, map[string]any{"clear": []string{"estimate_high_cents"}}, http.StatusUnprocessableEntity); got["code"] != "validation.by_admin_reason" {
		t.Fatalf("stima tolta d'ufficio senza motivo: %v", got)
	}
	e.admin.withReason("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"clear": []string{"estimate_high_cents"}}, "stima da rifare", http.StatusNoContent)
	if d := demandOf(); d["estimate_high_cents"] != nil || auditCount(t, e, "admin.by_admin") != before+1 {
		t.Fatalf("stima tolta d'ufficio: %v, registro %d → %d", d["estimate_high_cents"], before, auditCount(t, e, "admin.by_admin"))
	}

	// Con i blocchi per fase, dopo l'approvazione svuotare la stima è bloccato come modificarla.
	key2, id2 := e.request("Conservazione a norma", 4_000_000)
	budgetApprovato(t, id2)
	e.dm.do("POST", "/api/v1/elements/"+id2+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	e.approveAll(key2)
	if got := e.dm.do("PATCH", "/api/v1/demand/requests/"+id2, map[string]any{"clear": []string{"estimate_high_cents"}, "reason": "x"}, http.StatusUnprocessableEntity); got["code"] != "validation.field_locked" {
		t.Fatalf("stima svuotata dopo l'approvazione con i blocchi: %v", got)
	}
	if d := e.dm.do("GET", "/api/v1/elements/"+key2, nil, http.StatusOK)["demand"].(map[string]any); d["estimate_high_cents"] != float64(4_000_000) {
		t.Fatalf("stima dopo il rifiuto: %v", d["estimate_high_cents"])
	}
}
