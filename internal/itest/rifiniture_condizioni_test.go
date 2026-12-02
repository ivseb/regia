package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Condizioni dell'approvazione e avvio dell'esecuzione (rifiniture dopo la quarta ondata): con condizioni
// non ancora soddisfatte «Avvia l'esecuzione» chiede conferma, dice quali mancano e si fa solo scrivendo
// perché; la motivazione resta nella storia e nel registro. Le condizioni aperte si leggono anche per la
// Sintesi e la Panoramica (GET …/open-conditions).

// approveWithConditions fa approvare la richiesta da sponsor e PMO: il primo che decide mette le condizioni.
func approveWithConditions(t *testing.T, sponsor, pmo *user, approvals func(u *user) []any, conds []any) {
	t.Helper()
	for range 3 {
		for _, u := range []*user{sponsor, pmo} {
			for _, s := range approvals(u) {
				st := s.(map[string]any)
				if st["can_decide"] != true {
					continue
				}
				body := map[string]any{"decision": "approved"}
				if conds != nil {
					body = map[string]any{"decision": "approved_with_conditions", "condition_items": conds}
					conds = nil
				}
				u.do("POST", "/api/v1/approvals/steps/"+st["id"].(string)+"/decision", body, http.StatusNoContent)
			}
		}
	}
}

// transitionTo cerca nel dettaglio dell'elemento il passaggio verso «to».
func transitionTo(t *testing.T, u *user, key, to string) map[string]any {
	t.Helper()
	for _, tr := range u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["transitions"].([]any) {
		if m := tr.(map[string]any); m["to"] == to {
			return m
		}
	}
	return nil
}

func TestCondizioniAllAvvioDellaRichiesta(t *testing.T) {
	e := newOndataEnv(t, "condavvio")
	key, id := e.request("Firma digitale dei contratti", 2_000_000)
	budgetApprovato(t, id)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	approvals := func(u *user) []any { return e.approvals(u, key)[0]["steps"].([]any) }
	approveWithConditions(t, e.sponsor, e.pmo, approvals, []any{
		map[string]any{"text": "Parere del DPO", "owner_id": e.sponsor.member, "due": "2099-01-31"},
		map[string]any{"text": "Contratto con il fornitore firmato"},
	})
	if s := state(t, e.dm, key); s != "Pianificazione" {
		t.Fatalf("richiesta approvata con condizioni: %q", s)
	}

	// Le condizioni aperte, per la Sintesi.
	open := e.dm.do("GET", "/api/v1/elements/"+key+"/open-conditions", nil, http.StatusOK)["items"].([]any)
	if len(open) != 2 || open[0].(map[string]any)["text"] != "Parere del DPO" || open[0].(map[string]any)["owner"] != "sponsor" ||
		open[0].(map[string]any)["request"].(map[string]any)["key"] != key {
		t.Fatalf("condizioni aperte: %v", open)
	}

	// «Avvia l'esecuzione» avvisa (non blocca) e chiede la motivazione.
	tr := transitionTo(t, e.pmo, key, "In esecuzione")
	if tr == nil || tr["comment_required"] != true || len(tr["blocked"].([]any)) != 0 {
		t.Fatalf("passaggio di avvio: %v", tr)
	}
	g := gateOf(t, e.pmo, key, "In esecuzione", "condizioni_approvazione")
	if g == nil || g["passed"] != true || g["warning"] != true || !strings.Contains(g["message"].(string), "2 condizioni") ||
		!strings.Contains(g["message"].(string), "«Parere del DPO» (responsabile sponsor, entro il 31/01/2099)") {
		t.Fatalf("avviso delle condizioni: %v", g)
	}
	if rm := g["remedy"].(map[string]any); rm["kind"] != "tab" || rm["target"] != "approvazioni" {
		t.Fatalf("rimedio dell'avviso: %v", rm)
	}
	r := e.pmo.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.transition_warning_reason" {
		t.Fatalf("avvio senza motivazione: %v", r)
	}

	// Soddisfatte tutte, l'avvio torna normale.
	for _, c := range e.sponsor.do("GET", "/api/v1/elements/"+key+"/approval-conditions", nil, http.StatusOK)["items"].([]any) {
		e.admin.do("POST", "/api/v1/approval-conditions/"+c.(map[string]any)["id"].(string)+"/met", map[string]any{}, http.StatusOK)
	}
	if g := gateOf(t, e.pmo, key, "In esecuzione", "condizioni_approvazione"); g != nil {
		t.Fatalf("avviso con le condizioni soddisfatte: %v", g)
	}
	if tr := transitionTo(t, e.pmo, key, "In esecuzione"); tr["comment_required"] != false {
		t.Fatalf("motivazione non più richiesta: %v", tr)
	}
	// Riaperta una, si procede con la motivazione: resta nella storia e nel registro.
	c0 := e.sponsor.do("GET", "/api/v1/elements/"+key+"/approval-conditions", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)
	e.admin.do("POST", "/api/v1/approval-conditions/"+c0["id"].(string)+"/reopen", nil, http.StatusOK)
	e.pmo.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In esecuzione", "comment": "Il parere arriva entro fine mese"}, http.StatusOK)
	var found bool
	for _, a := range e.admin.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		if ad, _ := m["added"].(map[string]any); m["kind"] == "state" && ad["name"] == "In esecuzione" {
			ws, _ := ad["warnings"].([]any)
			found = ad["comment"] == "Il parere arriva entro fine mese" && len(ws) == 1 && strings.Contains(ws[0].(string), "Parere del DPO")
		}
	}
	if !found {
		t.Fatal("la storia dell'avvio deve avere la motivazione e l'avviso")
	}
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = 'element.transition'
		and entity_id::text = $2 and payload->>'reason' = 'Il parere arriva entro fine mese'`, e.tenantID, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("registro dell'avvio con la motivazione: %d", n)
	}
}

func TestCondizioniAllAvvioDelProgetto(t *testing.T) {
	e := newRuoliEnv(t, "condprj")
	u := e.users
	br := u["admin"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "Portale dei fornitori", "sponsor_id": u["sponsor"].member}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	for _, to := range []string{"Inviata", "Triage", "Valutazione"} {
		u["admin"].do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	u["admin"].do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_low_cents": 1_000_000, "estimate_high_cents": 2_000_000}, http.StatusNoContent)
	budgetApprovato(t, id)
	for _, to := range []string{"Prioritizzazione", "Approvazione"} {
		u["admin"].do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	stepsFor := func(x *user) []any {
		var out []any
		for _, s := range x.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"].([]any)[0].(map[string]any)["steps"].([]any) {
			out = append(out, s)
		}
		return out
	}
	approveWithConditions(t, u["sponsor"], u["pmo"], stepsFor, []any{map[string]any{"text": "Analisi dei rischi approvata"}})

	// La richiesta approvata è diventata il progetto (nascita automatica).
	ov := u["admin"].do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	var pk string
	for _, x := range []string{"project", "project_key"} {
		if v, ok := ov[x].(map[string]any); ok && v["key"] != nil {
			pk = v["key"].(string)
		}
	}
	if pk == "" {
		var err error
		err = needDB(t).Owner.QueryRow(context.Background(), `select s.key || '-' || p.number from project_requests pr
			join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id join spaces s on s.tenant_id = p.tenant_id and s.id = p.space_id
			where pr.tenant_id = $1 and pr.request_id::text = $2`, e.ten.TenantID, id).Scan(&pk)
		if err != nil {
			t.Fatalf("progetto nato dalla richiesta: %v", err)
		}
	}

	// La Panoramica le legge dalle richieste del progetto.
	open := u["editor"].do("GET", "/api/v1/elements/"+pk+"/open-conditions", nil, http.StatusOK)["items"].([]any)
	if len(open) != 1 || open[0].(map[string]any)["text"] != "Analisi dei rischi approvata" || open[0].(map[string]any)["request"].(map[string]any)["key"] != key {
		t.Fatalf("condizioni aperte del progetto: %v", open)
	}

	// «Avvia l'esecuzione» del progetto avvisa, con la richiesta da aprire.
	g := gateOf(t, u["editor"], pk, "In esecuzione", "condizioni_approvazione")
	if g == nil || g["warning"] != true || !strings.Contains(g["message"].(string), "Una condizione") || !strings.Contains(g["message"].(string), key) {
		t.Fatalf("avviso sul progetto: %v", g)
	}
	if rm := g["remedy"].(map[string]any); rm["kind"] != "link" || rm["target"] != "/e/"+key {
		t.Fatalf("rimedio sul progetto: %v", rm)
	}
	var pid string
	if err := needDB(t).Owner.QueryRow(context.Background(), `select project_id::text from project_requests where tenant_id = $1 and request_id::text = $2`, e.ten.TenantID, id).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	u["editor"].do("POST", "/api/v1/elements/"+pid+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusUnprocessableEntity)
	u["editor"].do("POST", "/api/v1/elements/"+pid+"/transitions", map[string]any{"to": "In esecuzione", "comment": "Il comitato ha dato il via"}, http.StatusOK)
	// La richiesta segue il progetto con il passaggio di sistema, senza chiedere niente.
	if s := state(t, u["admin"], key); s != "In esecuzione" {
		t.Fatalf("la richiesta deve seguire il progetto: %q", s)
	}
}
