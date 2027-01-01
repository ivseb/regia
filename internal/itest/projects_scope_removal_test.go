//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Togliere una parte approvata si chiede: resta nel piano finché chi firma non dice sì, e chi ha chiesto il lavoro lo sa.
func TestRemovingApprovedPartWaitsForTheSignature(t *testing.T) {
	e := newBudgetEnv(t, "togli")
	reqKey, reqID := e.request("Sportello digitale")
	pj := e.pm.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto sportello", "template": "agile", "no_phases": true}, http.StatusCreated)
	pk, pid := pj["key"].(string), pj["id"].(string)
	if _, err := e.d.Owner.Exec(context.Background(), `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, e.tenantID, pid, reqID); err != nil {
		t.Fatal(err)
	}
	e.admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/sponsor", map[string]any{"member_id": e.area.member, "reason": "prova"}, http.StatusOK)
	start, end := time.Now().UTC().AddDate(0, 0, 7).Format(time.DateOnly), time.Now().UTC().AddDate(0, 0, 28).Format(time.DateOnly)
	part := func(title string) string {
		t.Helper()
		return e.pm.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": title, "delivery_mode": "waterfall",
			"start": start, "end": end}, http.StatusCreated)["id"].(string)
	}
	counter, photos, chat := part("Sportello"), part("Foto"), part("Chat")
	// Prima della baseline il piano è ancora una bozza: si toglie e basta.
	e.pm.do("DELETE", "/api/v1/plan-items/"+part("Prova"), nil, http.StatusNoContent)
	e.pm.do("POST", "/api/v1/projects/"+pk+"/baselines", map[string]any{"note": "Approvato"}, http.StatusCreated)

	items := func() map[string]any {
		t.Helper()
		out := map[string]any{}
		for _, x := range e.pm.do("GET", "/api/v1/projects/"+pk+"/plan", nil, http.StatusOK)["items"].([]any) {
			it := x.(map[string]any)
			out[it["title"].(string)] = it["removal_asked"]
		}
		return out
	}
	change := func() map[string]any {
		t.Helper()
		return e.pm.do("GET", "/api/v1/projects/"+pk+"/change-requests", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)
	}
	told := func(u *user) string { return u.doRaw("GET", "/api/v1/notifications", nil).body }

	// Due parti tolte di seguito chiedono una firma sola, e chi firma le legge per nome.
	first := e.pm.do("DELETE", "/api/v1/plan-items/"+counter, nil, http.StatusOK)["change_request"]
	second := e.pm.do("DELETE", "/api/v1/plan-items/"+photos, nil, http.StatusOK)["change_request"]
	if first == second || first == "" {
		t.Fatalf("la seconda variazione riprende la prima: %v %v", first, second)
	}
	if got := items(); len(got) != 3 || got["Sportello"] != second || got["Foto"] != second || got["Chat"] != nil {
		t.Fatalf("le parti restano nel piano finché non c'è il sì: %v", got)
	}
	if c := change(); c["key"] != second || c["status"] != "pending" || !strings.Contains(c["title"].(string), "si toglie «Sportello», «Foto»") || len(c["deviations"].([]any)) != 2 {
		t.Fatalf("la variazione dice che cosa esce: %v", c)
	}
	if c := errorCode(e.pm.doRaw("DELETE", "/api/v1/plan-items/"+photos, nil)); c != "validation.projects.removal_asked" {
		t.Fatalf("già chiesto: %q", c)
	}
	if s := told(e.sponsor); !strings.Contains(s, "scope_asked") || !strings.Contains(s, "«Sportello», «Foto»") || !strings.Contains(s, reqKey) {
		t.Fatalf("chi ha chiesto il lavoro lo viene a sapere: %s", s)
	}

	// Chi firma la legge per intero anche se del progetto vede soltanto il portale; gli altri no.
	if _, err := e.d.Owner.Exec(context.Background(), `update role_assignments set role_id = (select id from roles where tenant_id = $1 and key = 'requester') where tenant_id = $1 and member_id = $2 and element_id is null`, e.tenantID, e.area.member); err != nil {
		t.Fatal(err)
	}
	seen := e.area.do("GET", "/api/v1/projects/"+pk+"/change-requests", nil, http.StatusOK)["items"].([]any)
	if len(seen) != 1 || seen[0].(map[string]any)["deviations"].([]any)[0].(map[string]any)["title"] == "" {
		t.Fatalf("chi firma non legge che cosa firma: %v", seen)
	}

	// Respinta: resta tutto com'era.
	e.decideInbox(e.area, "Change request: "+change()["key"].(string), "rejected")
	if got := items(); len(got) != 3 || got["Sportello"] != nil || got["Foto"] != nil {
		t.Fatalf("respinta, le parti restano: %v", got)
	}
	if s := told(e.sponsor); !strings.Contains(s, "scope_rejected") {
		t.Fatalf("l'esito arriva a chi ha chiesto il lavoro: %s", s)
	}

	// Approvata: esce solo quella chiesta, e la baseline nuova non la conta più.
	e.pm.do("DELETE", "/api/v1/plan-items/"+chat, nil, http.StatusOK)
	e.decideInbox(e.area, "Change request: "+change()["key"].(string), "approved")
	if got := items(); len(got) != 2 || got["Chat"] != nil {
		t.Fatalf("approvata, la parte esce: %v", got)
	}
	if c := change(); c["status"] != "approved" || c["new_baseline"] != 2.0 {
		t.Fatalf("la baseline nuova nasce con il sì: %v", c)
	}
	if n := e.pm.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"].(map[string]any); len(n["scope_removed"].([]any)) != 0 {
		t.Fatalf("dopo il sì non c'è più scostamento: %v", n["scope_removed"])
	}

	// Una modifica scritta a mano chiede altro: non si ritira da sola.
	e.pm.do("POST", "/api/v1/projects/"+pk+"/change-requests", map[string]any{"reason": "Serve un mese in più"}, http.StatusCreated)
	if c := errorCode(e.pm.doRaw("DELETE", "/api/v1/plan-items/"+photos, nil)); c != "validation.projects.removal_change_open" {
		t.Fatalf("variazione scritta a mano aperta: %q", c)
	}
	e.pm.do("POST", "/api/v1/change-requests/"+change()["id"].(string)+"/withdraw", nil, http.StatusOK)

	// Dove nessuna regola dice chi firma le modifiche, decide chi pianifica: la parte esce subito.
	if _, err := e.d.Owner.Exec(context.Background(), `delete from approval_policies where tenant_id = $1 and stage = 'Change request'`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	e.pm.do("DELETE", "/api/v1/plan-items/"+photos, nil, http.StatusNoContent)
	if got := items(); len(got) != 1 {
		t.Fatalf("senza firme previste la parte esce subito: %v", got)
	}
}

// Una parte annullata dal suo processo esce dal piano soltanto se la variazione è approvata: respinta, torna dov'era.
func TestCancelledPartComesBackWhenRejected(t *testing.T) {
	e := newBudgetEnv(t, "annulla")
	pj := e.pm.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto sportello", "template": "agile", "no_phases": true}, http.StatusCreated)
	pk := pj["key"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/sponsor", map[string]any{"member_id": e.area.member, "reason": "prova"}, http.StatusOK)
	wp := e.pm.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Sportello", "delivery_mode": "waterfall"}, http.StatusCreated)["id"].(string)
	e.pm.do("POST", "/api/v1/projects/"+pk+"/baselines", map[string]any{"note": "Approvato"}, http.StatusCreated)
	state := func() any { return e.pm.do("GET", "/api/v1/plan-items/"+wp, nil, http.StatusOK)["state"] }
	before := state()

	e.admin.do("POST", "/api/v1/elements/"+wp+"/transitions", map[string]any{"to": "Annullato", "comment": "Non serve"}, http.StatusOK)
	c := e.pm.do("GET", "/api/v1/projects/"+pk+"/change-requests", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)
	if c["status"] != "pending" || !strings.Contains(c["title"].(string), "si toglie «Sportello»") {
		t.Fatalf("annullare una parte apre la variazione: %v", c)
	}
	e.decideInbox(e.area, "Change request: "+c["key"].(string), "rejected")
	if got := state(); got != before {
		t.Fatalf("respinta, la parte torna com'era: %v invece di %v", got, before)
	}
}
