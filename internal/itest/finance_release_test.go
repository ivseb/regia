//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// moveTo porta un elemento in una fase, come lo fa chi amministra.
func (e *budgetEnv) moveTo(id, phase string) {
	e.t.Helper()
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": phase, "comment": "Prova"}, http.StatusOK)
}

// yearApproved è quanto risulta approvato nell'esercizio.
func (e *budgetEnv) yearApproved() int64 {
	e.t.Helper()
	for _, it := range e.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["fiscal_years"].([]any) {
		if y := it.(map[string]any); y["id"] == e.fy {
			return i64(y["allocated_cents"])
		}
	}
	e.t.Fatal("manca l'esercizio")
	return 0
}

// Una richiesta annullata lascia liberi i soldi dell'area, tranne ciò che ha già speso; se riparte li riprende, ma solo se
// nel frattempo non li ha presi un altro lavoro.
func TestCancelledRequestFreesTheAreaMoney(t *testing.T) {
	e := newBudgetEnv(t, "brel")
	period, ids := e.baseTree() // Sviluppo 150.000 €
	key, id := e.approvedOnArea("App per i clienti", ids["dev"], 12_000_000)
	e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": key, "cost_category_id": e.categories()["CONS"], "source": "invoice",
		"entry_date": "2026-03-10", "amount_cents": 2_000_000}, http.StatusCreated)
	check := func(what string, approved, used, year int64) {
		t.Helper()
		n := e.nodeOf(period, "Sviluppo")
		if i64(n["approved_cents"]) != approved || i64(n["committed_cents"]) != used || e.yearApproved() != year {
			t.Fatalf("%s: approvato %v, usato %v, anno %d; attesi %d, %d, %d", what, n["approved_cents"], n["committed_cents"], e.yearApproved(), approved, used, year)
		}
	}
	check("prima", 12_000_000, 12_000_000, 12_000_000)
	start := e.statusOf(key)
	e.moveTo(id, "Ritirata")
	check("annullata", 0, 2_000_000, 0)
	// Ciò che ha speso stava nel budget di allora: non risulta speso senza soldi, né nel lavoro né nell'elenco dei lavori.
	money := e.fin.do("GET", "/api/v1/demand/requests/"+key+"/finance", nil, http.StatusOK)
	work := asObj(asList(e.fin.do("GET", "/api/v1/finance/works?fiscal_year="+e.fy, nil, http.StatusOK)["works"])[0])
	if money["overrun_cents"] != nil || work["element_key"] != key || i64(work["left_cents"]) != 0 {
		t.Fatalf("annullata dopo una spesa regolare: %v, %v", money["overrun_cents"], work)
	}
	for _, m := range []map[string]any{money, work} {
		if i64(m["approved_cents"]) != 2_000_000 || i64(m["returned_cents"]) != 10_000_000 {
			t.Fatalf("annullata: approvato %v, tornato %v", m["approved_cents"], m["returned_cents"])
		}
	}
	e.moveTo(id, start)
	check("ripartita", 12_000_000, 12_000_000, 12_000_000)

	e.moveTo(id, "Ritirata")
	e.approvedOnArea("Portale agenti", ids["dev"], 10_000_000)
	e.moveTo(id, start)
	check("ripartita senza più soldi", 10_000_000, 12_000_000, 10_000_000)
}

// Il budget in attesa di decisione si ritira con la richiesta annullata: nessuno deve più approvarlo.
func TestCancelledRequestWithdrawsPendingBudget(t *testing.T) {
	e := newBudgetEnv(t, "brep")
	e.baseTree()
	key, id := e.request("App per i clienti")
	b := e.newBudget(key, e.categories()["CONS"], 1_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	inbox := func() (n int) {
		for _, it := range e.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if it.(map[string]any)["stage"] == "Budget 2026 · v1" {
				n++
			}
		}
		return n
	}
	if inbox() != 1 {
		t.Fatal("il budget aspetta lo sponsor")
	}
	e.moveTo(id, "Ritirata")
	if inbox() != 0 {
		t.Fatal("dopo l'annullamento non c'è più niente da decidere")
	}
	if got := e.fin.do("GET", "/api/v1/finance/budgets/"+b["id"].(string), nil, http.StatusOK)["status"]; got != "draft" {
		t.Fatalf("il budget torna in bozza: %v", got)
	}
}

// Chiudere un progetto dice quanto torna libero all'area che paga la sua richiesta, e poi succede.
func TestClosedProjectFreesTheAreaMoney(t *testing.T) {
	e := newBudgetEnv(t, "brec")
	period, ids := e.baseTree()
	_, reqID, prjKey, prjID, _ := e.returnPair("App per i clienti", period, ids["dev"])
	ctx := context.Background()
	if _, err := e.d.Owner.Exec(ctx, `update project_requests set carries_request_scope = true where project_id = $1`, prjID); err != nil {
		t.Fatal(err)
	}
	b := e.newBudget(reqID, e.categories()["CONS"], 9_000_000, map[string]any{"allocation_id": ids["dev"]})
	if _, err := e.d.Owner.Exec(ctx, `update budgets set status = 'approved', approved_at = now() where id = $1`, b["id"]); err != nil {
		t.Fatal(err)
	}
	pv := e.admin.do("GET", "/api/v1/projects/"+prjKey+"/close-preview", nil, http.StatusOK)["budget"].(map[string]any)
	if i64(pv["total_cents"]) != 12_000_000 {
		t.Fatalf("tornano i 30.000 del progetto e i 90.000 della richiesta: %v", pv)
	}
	e.admin.do("POST", "/api/v1/projects/"+prjKey+"/close-return", map[string]any{"reason": "Priorità cambiate"}, http.StatusOK)
	if n := e.nodeOf(period, "Sviluppo"); i64(n["approved_cents"]) != 0 || i64(n["reserve_cents"]) != 15_000_000 {
		t.Fatalf("Sviluppo riha tutti i suoi soldi: %v", n)
	}
}

// I soldi spostati verso un lavoro pagato da un'altra area li deve avere quell'area.
func TestMovingMoneyChecksTheReceivingArea(t *testing.T) {
	e := newBudgetEnv(t, "brem")
	period, ids := e.baseTree() // Sviluppo 150.000 €, Infrastruttura 100.000 €
	var keys []string
	line := func(title, node string, cents int64) string {
		t.Helper()
		key, _ := e.approvedOnArea(title, node, cents)
		keys = append(keys, key)
		for _, it := range e.fin.do("GET", "/api/v1/finance/budgets?element="+key, nil, http.StatusOK)["items"].([]any) {
			b := e.fin.do("GET", "/api/v1/finance/budgets/"+it.(map[string]any)["id"].(string), nil, http.StatusOK)
			return b["lines"].([]any)[0].(map[string]any)["id"].(string)
		}
		t.Fatal("manca il budget")
		return ""
	}
	from, to := line("App per i clienti", ids["dev"], 12_000_000), line("Rinnovo dei server", ids["inf"], 9_500_000)
	move := func(cents int64, status int) map[string]any {
		t.Helper()
		return e.fin.do("POST", "/api/v1/finance/transfers", map[string]any{"from_line_id": from, "to_line_id": to, "amount_cents": cents, "reason": "Prova"}, status)
	}
	if r := move(600_000, http.StatusUnprocessableEntity); r["code"] != "validation.finance.budget_exceeds_allocation" {
		t.Fatalf("Infrastruttura ha solo 5.000 € liberi: %v", r)
	}
	move(500_000, http.StatusCreated)
	if n := e.nodeOf(period, "Infrastruttura"); i64(n["approved_cents"]) != 10_000_000 {
		t.Fatalf("Infrastruttura paga i soldi arrivati: %v", n)
	}
	// I soldi spostati seguono il lavoro dovunque se ne legga l'importo, anche per categoria.
	for key, want := range map[string]int64{keys[0]: 11_500_000, keys[1]: 10_000_000} {
		sum := e.fin.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)["budget"].(map[string]any)
		if i64(sum["approved_cents"]) != want || i64(sum["total_cents"]) != want {
			t.Fatalf("sintesi di %s: %v, attesi %d", key, sum, want)
		}
		tot := e.fin.do("GET", "/api/v1/demand/requests/"+key+"/finance", nil, http.StatusOK)
		if c := tot["by_category"].([]any)[0].(map[string]any); i64(c["budget_cents"]) != want {
			t.Fatalf("categorie di %s: %v, attesi %d", key, c, want)
		}
	}
}

// Una revisione in attesa conta solo per quanto aggiunge: non si somma al budget che sostituirebbe, né a ciò che è già speso.
func TestPendingRevisionCountsWhatItAdds(t *testing.T) {
	e := newBudgetEnv(t, "brev")
	period, ids := e.baseTree()
	key, _ := e.approvedOnArea("App per i clienti", ids["dev"], 10_000_000)
	b := e.newBudget(key, e.categories()["CONS"], 13_000_000, map[string]any{"allocation_id": ids["dev"], "kind": "revised"})
	if _, err := e.d.Owner.Exec(context.Background(), `update budgets set status = 'submitted' where id = $1`, b["id"]); err != nil {
		t.Fatal(err)
	}
	check := func(what string, more, used int64) {
		t.Helper()
		y := e.fin.do("GET", "/api/v1/finance/works?fiscal_year="+e.fy, nil, http.StatusOK)
		n := e.nodeOf(period, "Sviluppo")
		if i64(y["pending_cents"]) != more || i64(n["pending_cents"]) != more || i64(y["free_cents"]) != i64(y["envelope_cents"])-used-more {
			t.Fatalf("%s: anno %v, area %v, liberi %v; in più attesi %d", what, y["pending_cents"], n["pending_cents"], y["free_cents"], more)
		}
		if w := y["works"].([]any)[0].(map[string]any); i64(w["pending_cents"]) != 13_000_000 {
			t.Fatalf("la riga dice quanto è stato chiesto: %v", w)
		}
	}
	check("revisione", 3_000_000, 10_000_000)
	e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": key, "cost_category_id": e.categories()["CONS"], "source": "invoice",
		"entry_date": "2026-03-10", "amount_cents": 12_000_000}, http.StatusCreated)
	check("già speso oltre il budget", 1_000_000, 12_000_000)
}
