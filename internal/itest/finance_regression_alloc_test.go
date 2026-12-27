//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Stanziamenti, ripartizioni e trasferimenti: i gruppi di rotte che muovono importi.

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
	{route: "POST /api/v1/budget/transfers", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, ids := f.base()
		body := map[string]any{"from_allocation_id": ids["dev"], "to_allocation_id": ids["inf"], "amount_cents": 100_000, "reason": "Spostamento"}
		fromBefore, toBefore := f.nodeAmount(ids["dev"]), f.nodeAmount(ids["inf"])
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/transfers", body: body, status: http.StatusCreated,
			// il nodo di partenza che non si vede risulta inesistente (422), non vietato
			denied:  []financeRegressionDenial{{who: "mk", status: 422}, {who: "team", status: 422}, {who: "sponsor", status: 422}},
			foreign: 422,
			verify: func() {
				// Chiesto dalla finanza senza una soglia: vale subito.
				if a, b := f.nodeAmount(ids["dev"]), f.nodeAmount(ids["inf"]); a != fromBefore-100_000 || b != toBefore+100_000 {
					f.t.Fatalf("importi dopo lo spostamento: %d %d", a, b)
				}
			}}
	}},
	{route: "POST /api/v1/budget/allocations/{id}/ask", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, ids := f.base()
		before := f.nodeAmount(ids["dev"])
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/allocations/" + ids["dev"] + "/ask", body: map[string]any{"amount_cents": 100_000, "reason": "Serve di più"},
			status: http.StatusCreated, denied: []financeRegressionDenial{{who: "mk", status: 404}, {who: "team", status: 404}, {who: "sponsor", status: 404}},
			verify: func() {
				if got := f.nodeAmount(ids["dev"]); got != before {
					f.t.Fatalf("importo prima della decisione: %d", got)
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
	e.approveTransfersAbove(50_000)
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
	for _, it := range e.admin.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["stage"] == "Spostamento di budget" {
			step = m["step_id"].(string)
		}
	}
	if step == "" {
		t.Fatal("il passo da decidere non è nella posta di chi decide")
	}
	for _, u := range []*user{e.team, e.mk, e.fin} {
		if r := u.doRaw("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "ok"}); r.status < 400 {
			t.Fatalf("%s ha deciso un passo che non è suo: %d %s", u.member, r.status, r.body)
		}
	}
	if amount(ids["dev"]) != dev0 || amount(ids["inf"]) != inf0 || movements() != mv0 {
		t.Fatal("una decisione negata ha mosso importi")
	}
	e.admin.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "ok"}, http.StatusNoContent)
	if amount(ids["dev"]) != dev0-100_000 || amount(ids["inf"]) != inf0+100_000 || movements() != mv0+2 {
		t.Fatalf("dopo la decisione: %d %d %d movimenti", amount(ids["dev"]), amount(ids["inf"]), movements()-mv0)
	}
}
