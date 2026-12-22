//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Stanziamenti, ripartizioni e trasferimenti: i gruppi di rotte che muovono importi.

// nodeAmount legge lo stanziato di un nodo come la finanza.
func (f *financeRegressionEnv) nodeAmount(id string) int64 {
	f.t.Helper()
	return i64(f.a.fin.do("GET", "/api/v1/budget/allocations/"+id, nil, http.StatusOK)["allocated_cents"])
}

// approvedLine crea un budget approvato e restituisce l'id di una sua riga (per i trasferimenti fra righe).
func (f *financeRegressionEnv) approvedLine(amount int64) string {
	f.t.Helper()
	f.base()
	key := f.a.approvaBudget(f.name("Budget approvato"), f.a.categories()["CONS"], amount)
	items := f.a.fin.do("GET", "/api/v1/finance/budgets?element="+key, nil, http.StatusOK)["items"].([]any)
	b := f.budgetOf(items[0].(map[string]any)["id"].(string))
	return b["lines"].([]any)[0].(map[string]any)["id"].(string)
}

var financeRegressionAllocationCases = []financeRegressionCase{
	{route: "POST /api/v1/budget/allocations", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		period, ids := f.base()
		_, elID := f.a.request(f.name("Richiesta con stanziamento"))
		body := map[string]any{"period_id": period, "parent_id": ids["dev"], "element_id": elID, "amount_cents": 1_000_000}
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/allocations", body: body, status: http.StatusCreated,
			denied: []financeRegressionDenial{{who: "mk"}, {who: "infra"}, {who: "team"}, {who: "sponsor"}, {who: "auditor"}},
			verify: func() {
				n := f.a.tree(f.a.fin, period)
				for _, x := range n {
					if x["element_id"] == elID && i64(x["allocated_cents"]) == 1_000_000 {
						return
					}
				}
				f.t.Fatalf("nodo dell'elemento non trovato nell'albero: %v", n)
			}}
	}},
	{route: "PATCH /api/v1/budget/allocations/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, ids := f.base()
		return financeRegressionCall{method: "PATCH", path: "/api/v1/budget/allocations/" + ids["dev"], body: map[string]any{"end_policy": "carry"},
			status: http.StatusOK, denied: []financeRegressionDenial{{who: "area"}, {who: "dev"}, {who: "auditor"}, {who: "mk", status: http.StatusNotFound}, {who: "team", status: http.StatusNotFound}},
			verify: func() {
				if got := f.a.fin.do("GET", "/api/v1/budget/allocations/"+ids["dev"], nil, http.StatusOK)["end_policy"]; got != "carry" {
					f.t.Fatalf("politica di fine periodo: %v", got)
				}
			}}
	}},
	{route: "PUT /api/v1/budget/allocations/{id}/amount", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, ids := f.base()
		return financeRegressionCall{method: "PUT", path: "/api/v1/budget/allocations/" + ids["dev"] + "/amount",
			body: map[string]any{"amount_cents": 14_000_000, "reason": "Rettifica"}, status: http.StatusOK,
			denied: []financeRegressionDenial{{who: "dev"}, {who: "mk", status: http.StatusNotFound}, {who: "team", status: http.StatusNotFound},
				{who: "sponsor", status: http.StatusNotFound}, {who: "auditor"}},
			verify: func() {
				if got := f.nodeAmount(ids["dev"]); got != 14_000_000 {
					f.t.Fatalf("stanziato dopo la rettifica: %d", got)
				}
			}}
	}},
	{route: "POST /api/v1/budget/allocations/{id}/distribute/preview", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, ids := f.base()
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/allocations/" + ids["it"] + "/distribute/preview",
			body: map[string]any{"mode": "equal"}, status: http.StatusOK, readOnly: true,
			denied: []financeRegressionDenial{{who: "mk", status: http.StatusNotFound}, {who: "dev", status: http.StatusNotFound}, {who: "team", status: http.StatusNotFound}}}
	}},
	{route: "POST /api/v1/budget/allocations/{id}/distribute", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, ids := f.base()
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/allocations/" + ids["it"] + "/distribute",
			body: map[string]any{"mode": "equal", "reason": "Piano"}, status: http.StatusOK,
			denied: []financeRegressionDenial{{who: "mk", status: http.StatusNotFound}, {who: "dev", status: http.StatusNotFound}, {who: "team", status: http.StatusNotFound}},
			verify: func() {
				if a, b := f.nodeAmount(ids["dev"]), f.nodeAmount(ids["inf"]); a != 20_000_000 || b != 20_000_000 {
					f.t.Fatalf("parti uguali: %d %d", a, b)
				}
			}}
	}},
	{route: "POST /api/v1/budget/transfers", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, ids := f.base()
		body := map[string]any{"from_allocation_id": ids["dev"], "to_allocation_id": ids["inf"], "amount_cents": 100_000, "reason": "Spostamento"}
		fromBefore, toBefore := f.nodeAmount(ids["dev"]), f.nodeAmount(ids["inf"])
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/transfers", body: body, status: http.StatusCreated,
			// il nodo di partenza che non si vede risulta inesistente (422), non vietato
			denied:  []financeRegressionDenial{{who: "mk", status: 422}, {who: "team", status: 422}, {who: "sponsor", status: 422}},
			foreign: 422,
			verify: func() {
				// Il trasferimento attende la decisione: gli importi dei nodi non si sono ancora mossi.
				if a, b := f.nodeAmount(ids["dev"]), f.nodeAmount(ids["inf"]); a != fromBefore || b != toBefore {
					f.t.Fatalf("importi prima della decisione: %d %d", a, b)
				}
			}}
	}},
	{route: "POST /api/v1/finance/transfers", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		from, to := f.approvedLine(600_000), f.approvedLine(400_000)
		body := map[string]any{"from_line_id": from, "to_line_id": to, "amount_cents": 100_000, "reason": "Riallocazione"}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/transfers", body: body, status: http.StatusCreated,
			denied: financeRegressionNoWrite(), foreign: 422,
			verify: func() {
				if n := len(f.a.fin.do("GET", "/api/v1/finance/transfers", nil, http.StatusOK)["items"].([]any)); n != 1 {
					f.t.Fatalf("trasferimenti registrati: %d", n)
				}
			}}
	}},
	{route: "POST /api/v1/finance/transfers/preview", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		from, to := f.approvedLine(600_000), f.approvedLine(400_000)
		body := map[string]any{"from_line_id": from, "to_line_id": to, "amount_cents": 100_000, "reason": "Riallocazione"}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/transfers/preview", body: body, status: http.StatusOK, readOnly: true,
			denied: financeRegressionNoWrite()}
	}},
}

func TestRegressionFinanceAllocationAllowed(t *testing.T) {
	financeRegressionAllowed(t, financeRegressionAllocationCases)
}
func TestRegressionFinanceAllocationDenied(t *testing.T) {
	financeRegressionDenied(t, financeRegressionAllocationCases)
}
func TestRegressionFinanceAllocationIsolated(t *testing.T) {
	financeRegressionIsolated(t, financeRegressionAllocationCases)
}

// Un trasferimento fra aree non sposta nulla finché non lo decide chi ne ha titolo: chi non è nella catena
// di approvazione non lo decide, e i movimenti del registro restano quelli di prima.
func TestRegressionFinanceTransferNeedsApproval(t *testing.T) {
	e := newBudgetEnv(t, "frtr")
	_, ids := e.baseTree()
	amount := func(id string) int64 {
		return i64(e.fin.do("GET", "/api/v1/budget/allocations/"+id, nil, http.StatusOK)["allocated_cents"])
	}
	movements := func() (n int) {
		if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from budget_movements where tenant_id = $1`, e.tenantID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	dev0, inf0, mv0 := amount(ids["dev"]), amount(ids["inf"]), movements()
	r := e.fin.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": ids["dev"], "to_allocation_id": ids["inf"],
		"amount_cents": 100_000, "reason": "Spostamento"}, http.StatusCreated)
	if r["status"] != "pending" {
		t.Fatalf("il trasferimento doveva attendere la decisione: %v", r)
	}
	if amount(ids["dev"]) != dev0 || amount(ids["inf"]) != inf0 || movements() != mv0 {
		t.Fatal("prima della decisione non si deve muovere nulla")
	}
	var step string
	for _, it := range e.area.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["stage"] == "Trasferimento di stanziamento" {
			step = m["step_id"].(string)
		}
	}
	if step == "" {
		t.Fatal("il passo da decidere non è nella posta del responsabile")
	}
	for _, u := range []*user{e.team, e.mk, e.fin} {
		if r := u.doRaw("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "ok"}); r.status < 400 {
			t.Fatalf("%s ha deciso un passo che non è suo: %d %s", u.member, r.status, r.body)
		}
	}
	if amount(ids["dev"]) != dev0 || amount(ids["inf"]) != inf0 || movements() != mv0 {
		t.Fatal("una decisione negata ha mosso importi")
	}
	e.area.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "ok"}, http.StatusNoContent)
	if amount(ids["dev"]) != dev0-100_000 || amount(ids["inf"]) != inf0+100_000 || movements() != mv0+2 {
		t.Fatalf("dopo la decisione: %d %d %d movimenti", amount(ids["dev"]), amount(ids["inf"]), movements()-mv0)
	}
}
