//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// gateOf cerca un controllo del passaggio verso «to» nel dettaglio dell'elemento.
func gateOf(t *testing.T, u *user, key, to, gate string) map[string]any {
	t.Helper()
	for _, tr := range u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["transitions"].([]any) {
		m := tr.(map[string]any)
		if m["to"] != to {
			continue
		}
		for _, g := range m["gates"].([]any) {
			if gm := g.(map[string]any); gm["key"] == gate {
				return gm
			}
		}
	}
	return nil
}

// Il budget entra nelle condizioni dei processi. Nel processo di partenza la richiesta non chiede
// l'approvazione con un budget non ancora approvato; l'avvio dell'esecuzione chiede conferma; la
// Sintesi avvisa «budget non approvato»; chi amministra il processo cambia o toglie il controllo.
func TestBudgetNelleCondizioni(t *testing.T) {
	e := newOndataEnv(t, "budgetcond")
	catenaSeparata(t, e) // qui la richiesta ha la sua approvazione dopo quella del budget
	key, id := e.request("Gestione documentale", 4_000_000)

	// Budget in bozza: «Chiedi l'approvazione» è bloccato, con il rimedio che porta al budget.
	fy := e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cats := map[string]string{}
	for _, c := range e.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	b := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 3_500_000}}}, http.StatusCreated)
	g := gateOf(t, e.dm, key, "Approvazione", "budget_approvato")
	if g == nil || g["passed"] != false || g["remedy"].(map[string]any)["kind"] != "budget" {
		t.Fatalf("controllo del budget con la proposta in bozza: %v", g)
	}
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusUnprocessableEntity)

	// La Sintesi avvisa e mette il budget tra le cose che mancano.
	sum := e.dm.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)
	bud := sum["budget"].(map[string]any)
	if bud["warning"] != true || bud["state"] != "bozza" || bud["approved"] != false || i64(bud["total_cents"]) != 3_500_000 {
		t.Fatalf("budget nella Sintesi: %v", bud)
	}
	found := false
	for _, a := range sum["missing"].([]any) {
		m := a.(map[string]any)
		if m["kind"] == "budget_unapproved" {
			found = true
		}
		if m["kind"] == "blocked" && m["who"] != nil {
			t.Fatalf("il blocco usa il passaggio come una persona: %v", m)
		}
		if m["kind"] == "blocked" && strings.Contains(m["detail"].(string), "budget") && (m["step"] != "Chiedi l'approvazione" || m["remedy"] == nil) {
			t.Fatalf("blocco del budget nella Sintesi: %v", m)
		}
	}
	if !found {
		t.Fatalf("la Sintesi non avvisa del budget: %v", sum["missing"])
	}
	// Il demand manager non amministra il processo: niente controllo da cambiare.
	if sum["budget_check"] != nil {
		t.Fatalf("il demand manager vede il controllo del processo: %v", sum["budget_check"])
	}

	// Inviato, ancora bloccato; approvato dallo sponsor, la richiesta chiede l'approvazione.
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusUnprocessableEntity)
	decideFirst(t, e.sponsor, "Budget 2026 · v1")
	if g := gateOf(t, e.dm, key, "Approvazione", "budget_approvato"); g == nil || g["passed"] != true {
		t.Fatalf("controllo del budget approvato: %v\n%v\n%v", g, e.dm.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)["budget"], e.fin.do("GET", "/api/v1/finance/budgets/"+b["id"].(string), nil, http.StatusOK)["status"])
	}
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	sum = e.dm.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)
	if bud := sum["budget"].(map[string]any); bud["warning"] != false || bud["state"] != "approvato" {
		t.Fatalf("budget approvato nella Sintesi: %v", bud)
	}
	// Nella decisione stima e budget affiancati.
	dec := sum["decision"].(map[string]any)
	if i64(dec["estimate_cents"]) != 4_000_000 || i64(dec["budget_cents"]) != 3_500_000 || dec["budget_state"] != "approvato" {
		t.Fatalf("numeri della decisione: %v", dec)
	}

	// Una richiesta senza budget: nel modo predefinito non chiede l'approvazione, e il blocco porta al budget.
	key2, id2 := e.request("Sportello digitale", 1_000_000)
	if g := gateOf(t, e.dm, key2, "Approvazione", "budget_approvato"); g == nil || g["passed"] != false || g["remedy"].(map[string]any)["kind"] != "budget" {
		t.Fatalf("controllo senza budget: %v", g)
	}
	e.dm.do("POST", "/api/v1/elements/"+id2+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusUnprocessableEntity)

	// Chi amministra il processo vede il controllo (rigido per i processi nuovi) e lo può cambiare.
	sum = e.admin.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)
	bc := sum["budget_check"].(map[string]any)
	if bc["mode"] != "strict" || bc["process_key"] != "demand_standard" || len(bc["steps"].([]any)) != 1 {
		t.Fatalf("controllo del budget per l'amministratore: %v", bc)
	}
	e.dm.do("POST", "/api/v1/elements/"+key+"/budget-check", map[string]any{"mode": "soft"}, http.StatusForbidden)
	e.admin.do("POST", "/api/v1/elements/"+key+"/budget-check", map[string]any{"mode": "sempre"}, http.StatusUnprocessableEntity)
	// «Basta che il budget non sia in sospeso»: senza budget si passa, con il budget in bozza no.
	if got := e.admin.do("POST", "/api/v1/elements/"+key+"/budget-check", map[string]any{"mode": "soft"}, http.StatusOK); got["mode"] != "soft" {
		t.Fatalf("controllo morbido: %v", got)
	}
	if g := gateOf(t, e.dm, key2, "Approvazione", "budget_approvato"); g == nil || g["passed"] != true {
		t.Fatalf("controllo morbido senza budget: %v", g)
	}
	key3, id3 := e.request("Firma remota", 1_000_000)
	e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key3, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 900_000}}}, http.StatusCreated)
	e.dm.do("POST", "/api/v1/elements/"+id3+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusUnprocessableEntity)
	e.dm.do("POST", "/api/v1/elements/"+id2+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	if bud := e.dm.do("GET", "/api/v1/elements/"+key2+"/summary", nil, http.StatusOK)["budget"].(map[string]any); bud["warning"] != true || bud["state"] != "nessuno" {
		t.Fatalf("Sintesi di una richiesta senza budget in approvazione: %v", bud)
	}

	// Chi preferisce l'altro modello lo spegne: anche con il budget in bozza la richiesta passa.
	e.admin.do("POST", "/api/v1/elements/"+key+"/budget-check", map[string]any{"mode": "off"}, http.StatusOK)
	if g := gateOf(t, e.dm, key3, "Approvazione", "budget_approvato"); g != nil {
		t.Fatalf("controllo spento ma ancora presente: %v", g)
	}
	e.dm.do("POST", "/api/v1/elements/"+id3+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	if bc := e.admin.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)["budget_check"].(map[string]any); bc["mode"] != "off" {
		t.Fatalf("controllo spento: %v", bc)
	}
	// Riacceso rigido (come farebbe un'organizzazione che esisteva già, dall'avviso).
	e.admin.do("POST", "/api/v1/elements/"+key+"/budget-check", map[string]any{"mode": "strict"}, http.StatusOK)

	// L'avvio dell'esecuzione chiede conferma senza budget approvato, ma non blocca.
	e.approveAll(key2)
	if s := state(t, e.dm, key2); s != "Pianificazione" {
		t.Fatalf("richiesta senza budget dopo l'approvazione: %q", s)
	}
	w := gateOf(t, e.pmo, key2, "In esecuzione", "budget_avvio")
	if w == nil || w["passed"] != true || w["warning"] != true || w["remedy"] == nil {
		t.Fatalf("conferma del budget all'avvio: %v", w)
	}
	e.pmo.do("POST", "/api/v1/elements/"+id2+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusOK)
}

// Gli avvisi di blocco dicono dove si rimedia; gli errori di approvazione usano i nomi, non le
// chiavi; «Chi approva» avvisa dei ruoli che le richieste aperte non hanno.
func TestRimedioDeiControlli(t *testing.T) {
	e := newOndataEnv(t, "rimedio")
	ctx := context.Background()
	// Una richiesta in Valutazione senza stima e una in Prioritizzazione senza sponsor.
	r := e.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Archivio contratti"}, http.StatusCreated)
	key, id := r["key"].(string), r["id"].(string)
	for _, to := range []string{"Inviata", "Triage", "Valutazione"} {
		e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	if g := gateOf(t, e.dm, key, "Prioritizzazione", "stima"); g == nil || g["remedy"].(map[string]any)["kind"] != "estimate" {
		t.Fatalf("rimedio della stima: %v", g)
	}
	e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_high_cents": 2_000_000}, http.StatusNoContent)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Prioritizzazione"}, http.StatusOK)
	g := gateOf(t, e.dm, key, "Approvazione", "sponsor")
	if g == nil || g["passed"] != false {
		t.Fatalf("controllo dello sponsor: %v", g)
	}
	if rm := g["remedy"].(map[string]any); rm["kind"] != "roles" || rm["target"] != "sponsor" {
		t.Fatalf("rimedio dello sponsor: %v", rm)
	}
	// Nella Sintesi il blocco dice il passaggio e il rimedio, non «chi».
	for _, a := range e.dm.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)["missing"].([]any) {
		m := a.(map[string]any)
		if m["kind"] == "blocked" && (m["step"] != "Chiedi l'approvazione" || m["who"] != nil || m["remedy"] == nil) {
			t.Fatalf("blocco nella Sintesi: %v", m)
		}
	}

	// Un iter che chiede un ruolo che la richiesta non ha: l'errore usa il nome del ruolo.
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into stakeholders (tenant_id, element_id, role_id, member_id)
			select app_tenant(), $1, r.id, $2 from stakeholder_roles r where r.key = 'sponsor'`, id, e.sponsor.member)
		return err
	})
	var policyID string
	e.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `update approval_policies set rules = jsonb_set(rules, '{rules,0,steps,0,approvers}', '[{"role":"business_owner"}]')
			where stage = 'Approvazione' returning id::text`).Scan(&policyID)
	})
	budgetApprovato(t, id) // qui si prova l'errore del ruolo, non il controllo del budget
	got := e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusUnprocessableEntity)
	params, _ := got["params"].(map[string]any)
	if got["code"] != "validation.approval.role_missing" || params["role"] == "business_owner" || params["role"] == "" || strings.Contains(got["detail"].(string), "business_owner") {
		t.Fatalf("errore del ruolo mancante: %v", got)
	}

	// «Chi approva»: l'anteprima dice quante richieste aperte non hanno il ruolo.
	pol := e.admin.do("GET", "/api/v1/approval-policies/"+policyID, nil, http.StatusOK)
	rules := pol["rules"].(map[string]any)
	pv := e.admin.do("POST", "/api/v1/approval-policies/"+policyID+"/preview", map[string]any{"rules": rules}, http.StatusOK)
	gap := false
	for _, c := range pv["changes"].([]any) {
		m := c.(map[string]any)
		if m["code"] == "role_missing_open" {
			p := m["params"].(map[string]any)
			gap = p["role_key"] == "business_owner" && i64(p["count"]) >= 1
		}
	}
	if !gap {
		t.Fatalf("anteprima senza l'avviso del ruolo mancante: %v", pv["changes"])
	}
}
