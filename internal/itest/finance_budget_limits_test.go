//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// amountError prova a cambiare l'importo di un'area e controlla il codice dell'errore.
func (e *budgetEnv) amountError(id string, amount int64, code string) {
	e.t.Helper()
	r := e.fin.doRaw("PUT", "/api/v1/budget/allocations/"+id+"/amount", map[string]any{"amount_cents": amount})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, code) {
		e.t.Fatalf("importo %d: atteso %s, avuto %d %s", amount, code, r.status, r.body)
	}
}

// approvedOnArea approva un budget che attinge direttamente dall'area e restituisce la chiave e l'id della richiesta.
func (e *budgetEnv) approvedOnArea(title, node string, amount int64) (key, id string) {
	e.t.Helper()
	key, id = e.request(title)
	b := e.newBudget(key, e.categories()["CONS"], amount, map[string]any{"allocation_id": node})
	if _, err := e.d.Owner.Exec(context.Background(), `update budgets set status = 'approved', approved_at = now() where id = $1`, b["id"]); err != nil {
		e.t.Fatal(err)
	}
	return key, id
}

func (e *budgetEnv) nodeOf(period, label string) map[string]any {
	e.t.Helper()
	n := e.tree(e.fin, period)[label]
	if n == nil {
		e.t.Fatalf("manca il nodo %q", label)
	}
	return n
}

// Un'area non scende sotto ciò che ha già approvato, e quei soldi non si dividono né si spostano altrove.
func TestAreaKeepsApprovedMoney(t *testing.T) {
	e := newBudgetEnv(t, "blka")
	period, ids := e.baseTree()
	e.approvedOnArea("App per i clienti", ids["dev"], 12_000_000)
	if n := e.nodeOf(period, "Sviluppo"); i64(n["reserve_cents"]) != 3_000_000 || i64(n["approved_cents"]) != 12_000_000 {
		t.Fatalf("la parte non promessa di Sviluppo: %v", n)
	}
	e.amountError(ids["dev"], 11_000_000, "approved_exceeded")
	e.fin.do("PUT", "/api/v1/budget/allocations/"+ids["dev"]+"/amount", map[string]any{"amount_cents": 12_000_000}, http.StatusOK)
	r := e.fin.doRaw("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": ids["dev"], "to_allocation_id": ids["inf"], "amount_cents": 100, "reason": "Prova"})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "transfer_available") {
		t.Fatalf("lo spostamento di soldi già approvati: %d %s", r.status, r.body)
	}
	// Il padre: 40 milioni, 22 divisi; con 15 approvati direttamente ne restano 3 da dividere.
	e.approvedOnArea("Rinnovo dei sistemi", ids["it"], 15_000_000)
	e.amountError(ids["inf"], 13_000_001, "approved_exceeded")
	e.amountError(ids["it"], 36_000_000, "approved_exceeded")
	e.fin.do("PUT", "/api/v1/budget/allocations/"+ids["inf"]+"/amount", map[string]any{"amount_cents": 13_000_000}, http.StatusOK)
}

// Un'area che ha diviso tutto dice di scegliere un reparto, non «disponibili 0 su 0».
func TestBudgetOnFullyDividedAreaExplains(t *testing.T) {
	e := newBudgetEnv(t, "blfd")
	_, ids := e.baseTree()
	e.fin.do("PUT", "/api/v1/budget/allocations/"+ids["inf"]+"/amount", map[string]any{"amount_cents": 25_000_000}, http.StatusOK)
	key, _ := e.request("Accessibilità del portale")
	b := e.newBudget(key, e.categories()["CONS"], 1_000_000, map[string]any{"allocation_id": ids["it"]})
	r := e.fin.doRaw("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil)
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "budget_area_all_divided") {
		t.Fatalf("invio su un'area tutta divisa: %d %s", r.status, r.body)
	}
}

// Sopra la soglia i soldi di un'area si spostano solo con la decisione dell'organo, anche verso i non assegnati: togliere a
// mano da una parte e aggiungere dall'altra la aggirava.
func TestTransferThresholdCannotBeBypassed(t *testing.T) {
	e := newBudgetEnv(t, "blth")
	period, ids := e.baseTree()
	e.openPeriods(e.periods(e.fy))
	e.fin.do("PUT", "/api/v1/budget/settings", map[string]any{"transfer_threshold_cents": 1_000_000}, http.StatusOK)
	e.amountError(ids["mkt"], 15_000_000, "over_threshold")
	r := e.fin.doRaw("PUT", "/api/v1/budget/periods/"+period+"/areas", map[string]any{"areas": []map[string]any{
		{"allocation_id": ids["dev"], "amount_cents": 4_000_000}, {"allocation_id": ids["inf"], "amount_cents": 24_000_000}}})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "over_threshold") {
		t.Fatalf("la divisione tra le aree aggira la soglia: %d %s", r.status, r.body)
	}
	e.fin.do("PUT", "/api/v1/budget/allocations/"+ids["mkt"]+"/amount", map[string]any{"amount_cents": 19_000_000}, http.StatusOK)
	// Dai non assegnati a un'area e ritorno, sotto soglia: vale subito.
	give := func(from, to string, amount int64) {
		t.Helper()
		if r := e.fin.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": from, "to_allocation_id": to, "amount_cents": amount, "reason": "Prova"}, http.StatusCreated); r["status"] != "approved" {
			t.Fatalf("spostamento: %v", r)
		}
	}
	give(ids["root"], ids["mkt"], 1_000_000)
	if n := e.nodeOf(period, "Marketing"); i64(n["allocated_cents"]) != 20_000_000 {
		t.Fatalf("Marketing dopo l'aumento: %v", n)
	}
	give(ids["mkt"], ids["root"], 500_000)
	if n := e.nodeOf(period, "Marketing"); i64(n["allocated_cents"]) != 19_500_000 {
		t.Fatalf("Marketing dopo la restituzione: %v", n)
	}
	e.mk.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": ids["root"], "to_allocation_id": ids["mkt"], "amount_cents": 100, "reason": "Prova"}, http.StatusUnprocessableEntity)
}

// Un'area tolta si rimette, e il tipo di spesa si corregge sulla riga che c'è.
func TestRemovedAreaComesBack(t *testing.T) {
	e := newBudgetEnv(t, "blrb")
	period, ids := e.baseTree()
	url := "/api/v1/budget/allocations/" + ids["mkt"]
	e.fin.do("PUT", url+"/amount", map[string]any{"amount_cents": 0}, http.StatusOK)
	e.fin.do("PATCH", url, map[string]any{"archived": true}, http.StatusOK)
	n := e.alloc(e.fin, period, ids["root"], map[string]any{"org_unit_id": e.marketing, "amount_cents": 5_000_000}, http.StatusCreated)
	if n["id"] != ids["mkt"] || n["archived"] != false || i64(n["allocated_cents"]) != 5_000_000 {
		t.Fatalf("l'area rimessa: %v", n)
	}
	if got := e.fin.do("PATCH", url, map[string]any{"nature": "capex"}, http.StatusOK)["nature"]; got != "capex" {
		t.Fatalf("tipo di spesa: %v", got)
	}
	if got := e.fin.do("PATCH", url, map[string]any{"nature": ""}, http.StatusOK)["nature"]; got != nil {
		t.Fatalf("tipo di spesa tolto: %v", got)
	}
	e.fin.do("PATCH", url, map[string]any{"nature": "altro"}, http.StatusUnprocessableEntity)
}

// Lo speso di un'area è quello dei lavori che paga: della richiesta e del suo progetto, contati una volta sola, e chi
// spende più del suo budget toglie soldi all'area.
func TestAreaCountsWhatItsWorksSpend(t *testing.T) {
	e := newBudgetEnv(t, "blsp")
	period, ids := e.baseTree()
	reqKey, reqID := e.approvedOnArea("App per i clienti", ids["dev"], 10_000_000)
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto app", "template": "mixed"}, http.StatusCreated)
	if _, err := e.d.Owner.Exec(context.Background(), `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, e.tenantID, p["id"], reqID); err != nil {
		t.Fatal(err)
	}
	cost := func(el, kind string, amount int64) {
		t.Helper()
		e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": el, "cost_category_id": e.categories()["CONS"], "kind": kind,
			"entry_date": "2026-03-10", "amount_cents": amount}, http.StatusCreated)
	}
	cost(reqKey, "actual", 2_000_000)
	cost(p["key"].(string), "actual", 3_000_000)
	cost(p["key"].(string), "committed", 1_000_000)
	for _, label := range []string{"Sviluppo", "Direzione IT", "Plafond 2026"} {
		if n := e.nodeOf(period, label); i64(n["spent_cents"]) != 5_000_000 || i64(n["orders_cents"]) != 1_000_000 || i64(n["committed_cents"]) != 10_000_000 {
			t.Fatalf("%s: %v", label, n)
		}
	}
	cost(p["key"].(string), "actual", 6_000_000)
	if n := e.nodeOf(period, "Sviluppo"); i64(n["committed_cents"]) != 12_000_000 || i64(n["residual_cents"]) != 3_000_000 || i64(n["approved_cents"]) != 10_000_000 {
		t.Fatalf("oltre il budget di 2 milioni: %v", n)
	}
}
