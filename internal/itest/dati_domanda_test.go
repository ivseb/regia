package itest

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
)

// approveAll fa decidere a sponsor e PMO tutti i passi aperti della richiesta di approvazione più recente.
func (e *ondataEnv) approveAll(key string) {
	e.t.Helper()
	for range 3 {
		for _, u := range []*user{e.sponsor, e.pmo} {
			for _, s := range e.approvals(u, key)[0]["steps"].([]any) {
				st := s.(map[string]any)
				if st["can_decide"] == true {
					u.do("POST", "/api/v1/approvals/steps/"+st["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
				}
			}
		}
	}
}

// G7: i dati della domanda si cambiano dopo la creazione e le date si svuotano; cambiare l'obbligo
// normativo chiede il perché. G5: dopo l'approvazione cambiare la stima chiede il perché, e superare
// l'approvato resta nella storia, nel registro e nella Sintesi.
func TestDatiDomandaDopoLaCreazione(t *testing.T) {
	e := newOndataEnv(t, "datidomanda")
	key, id := e.request("Conservazione a norma", 4_000_000)
	patch := func(u *user, body map[string]any, want int) map[string]any {
		return u.do("PATCH", "/api/v1/demand/requests/"+id, body, want)
	}
	demandOf := func() map[string]any {
		return e.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["demand"].(map[string]any)
	}

	// G7: motivazione, scadenza normativa e data desiderata; l'obbligo chiede il perché.
	patch(e.dm, map[string]any{"driver": "regulatory", "regulatory_deadline": "2027-06-30", "desired_date": "2027-03-01"}, http.StatusNoContent)
	if got := patch(e.dm, map[string]any{"is_mandatory": true}, http.StatusUnprocessableEntity); got["code"] != "validation.demand.reason_mandatory" {
		t.Fatalf("obbligo senza motivazione: %v", got)
	}
	patch(e.dm, map[string]any{"is_mandatory": true, "reason": "Regolamento eIDAS 2"}, http.StatusNoContent)
	if d := demandOf(); d["driver"] != "regulatory" || d["is_mandatory"] != true || d["regulatory_deadline"] == nil || d["desired_date"] == nil {
		t.Fatalf("dati della domanda: %v", d)
	}
	// Le date e la motivazione si svuotano; lo stesso valore dell'obbligo non chiede il perché.
	patch(e.dm, map[string]any{"desired_date": "", "regulatory_deadline": "", "driver": "", "is_mandatory": true}, http.StatusNoContent)
	if d := demandOf(); d["desired_date"] != nil || d["regulatory_deadline"] != nil || d["driver"] != nil {
		t.Fatalf("date non svuotate: %v", d)
	}
	patch(e.dm, map[string]any{"desired_date": "2027-02-30"}, http.StatusUnprocessableEntity)
	patch(e.cur, map[string]any{"driver": "risk"}, http.StatusNoContent) // chi scrive l'elemento può (permesso element.write)

	// G5: approvata per 40.000 €; poi la stima sale a 90.000 €.
	budgetApprovato(t, id) // si chiede l'approvazione con il budget approvato (N2)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	e.approveAll(key)
	if s := state(t, e.dm, key); s != "Pianificazione" {
		t.Fatalf("richiesta dopo l'approvazione: %q", s)
	}
	// Con i blocchi per fase del processo di partenza la stima approvata non si cambia più (blocchi_fase_test.go).
	if got := patch(e.dm, map[string]any{"estimate_high_cents": 9_000_000, "reason": "x"}, http.StatusUnprocessableEntity); got["code"] != "validation.field_locked" {
		t.Fatalf("stima dopo l'approvazione con i blocchi: %v", got)
	}
	// Un'organizzazione che non ha accettato i blocchi (proposta ancora da decidere) tiene la motivazione
	// e la segnalazione dell'importo oltre l'approvato.
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `insert into type_lock_settings (tenant_id, type_id, mode)
			select app_tenant(), id, 'proposed' from element_types where key = 'business_request'`)
		return err
	})
	if got := patch(e.dm, map[string]any{"estimate_high_cents": 9_000_000}, http.StatusUnprocessableEntity); got["code"] != "validation.demand.reason_after_approval" {
		t.Fatalf("stima dopo l'approvazione senza motivazione: %v", got)
	}
	patch(e.dm, map[string]any{"estimate_high_cents": 9_000_000, "reason": "integrazione con il protocollo"}, http.StatusNoContent)
	over := false
	for _, a := range e.dm.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		if m["field_key"] == "estimate_over" {
			ad := m["added"].(map[string]any)
			over = i64(ad["excess_cents"]) == 5_000_000 && i64(ad["approved_cents"]) == 4_000_000 && ad["reason"] == "integrazione con il protocollo"
		}
	}
	if !over {
		t.Fatal("la storia non dice che la stima supera l'approvato")
	}
	found := false
	for _, a := range e.dm.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)["missing"].([]any) {
		if m := a.(map[string]any); m["kind"] == "estimate_over" && i64(m["count"]) == 5_000_000 {
			found = true
		}
	}
	if !found {
		t.Fatal("la Sintesi non avvisa della stima oltre l'approvato")
	}
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = 'demand.estimate_over_approved'`, e.tenantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("registro della stima oltre l'approvato: %d %v", n, err)
	}
	// Una modifica che non tocca la stima non chiede il perché.
	patch(e.dm, map[string]any{"desired_date": "2027-05-01"}, http.StatusNoContent)
}

// G6: chi deve decidere un budget ne vede le righe e il confronto con la versione precedente, anche
// senza il permesso della finanza; chi non c'entra no.
func TestBudgetVistoDaChiDecide(t *testing.T) {
	e := newOndataEnv(t, "budgetsponsor")
	key, _ := e.request("Nuovo CRM", 4_000_000)
	fy := e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cats := map[string]string{}
	for _, c := range e.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	b1 := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 3_000_000}}}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b1["id"].(string)+"/submit", nil, http.StatusOK)

	stepOf := func(u *user) string {
		for _, it := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if m := it.(map[string]any); m["approval_subject"] == "budget" {
				return m["step_id"].(string)
			}
		}
		t.Fatal("nessun budget nella posta dello sponsor")
		return ""
	}
	step := stepOf(e.sponsor)
	// Lo sponsor non ha la finanza; il curioso non decide.
	e.sponsor.do("GET", "/api/v1/finance/budgets/"+b1["id"].(string), nil, http.StatusForbidden)
	e.cur.do("GET", "/api/v1/approvals/steps/"+step+"/budget", nil, http.StatusForbidden)
	rv := e.sponsor.do("GET", "/api/v1/approvals/steps/"+step+"/budget", nil, http.StatusOK)
	bud := rv["budget"].(map[string]any)
	if len(bud["lines"].([]any)) != 1 || i64(bud["total_cents"]) != 3_000_000 || rv["previous"] != nil {
		t.Fatalf("budget in decisione, prima versione: %v", rv)
	}
	e.sponsor.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)

	// La revisione: più consulenze e una voce nuova. Lo sponsor vede il confronto con la v1.
	b2 := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy, "kind": "revised"}, http.StatusCreated)
	e.fin.do("PUT", "/api/v1/finance/budgets/"+b2["id"].(string)+"/lines", map[string]any{"lines": []map[string]any{
		{"cost_category_id": cats["CONS"], "amount_cents": 3_500_000}, {"cost_category_id": cats["PERS"], "amount_cents": 1_000_000}}}, http.StatusOK)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b2["id"].(string)+"/submit", nil, http.StatusOK)
	rv = e.sponsor.do("GET", "/api/v1/approvals/steps/"+stepOf(e.sponsor)+"/budget", nil, http.StatusOK)
	prev, _ := rv["previous"].(map[string]any)
	if prev == nil || prev["version"].(float64) != 1 || len(rv["changes"].([]any)) != 2 {
		t.Fatalf("confronto con la versione precedente: %v", rv)
	}
}
