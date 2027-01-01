//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Budget di progetto: creazione, righe, invio, eliminazione della bozza, collegamento a un nodo e importo approvato.

var financeRegressionBudgetCases = []financeRegressionCase{
	{route: "POST /api/v1/finance/budgets", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		key, _ := f.a.request(f.name("Richiesta del budget"))
		body := map[string]any{"element": key, "fiscal_year_id": f.a.fy,
			"lines": []map[string]any{{"cost_category_id": f.a.categories()["CONS"], "amount_cents": 1_000_000}}}
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/budgets", body: body, status: http.StatusCreated,
			denied: financeRegressionNoWrite(),
			verify: func() {
				items := f.a.fin.do("GET", "/api/v1/finance/budgets?element="+key, nil, http.StatusOK)["items"].([]any)
				if len(items) != 1 || i64(items[0].(map[string]any)["total_cents"]) != 1_000_000 || items[0].(map[string]any)["status"] != "draft" {
					f.t.Fatalf("budget creato: %v", items)
				}
			}}
	}},
	{route: "PUT /api/v1/finance/budgets/{id}/lines", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, id := f.draftBudget()
		body := map[string]any{"lines": []map[string]any{{"cost_category_id": f.a.categories()["LIC"], "amount_cents": 2_500_000}}}
		return financeRegressionCall{method: "PUT", path: "/api/v1/finance/budgets/" + id + "/lines", body: body, status: http.StatusOK,
			denied: financeRegressionNoWrite(),
			verify: func() {
				if b := f.budgetOf(id); i64(b["total_cents"]) != 2_500_000 || len(b["lines"].([]any)) != 1 {
					f.t.Fatalf("righe dopo il salvataggio: %v", b)
				}
			}}
	}},
	{route: "PUT /api/v1/demand/requests/{ref}/budget", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		f.base()
		key, _ := f.a.request(f.name("Richiesta con il suo budget"))
		path := "/api/v1/demand/requests/" + key + "/budget"
		body := map[string]any{"fiscal_year_id": f.a.fy, "lines": []map[string]any{{"cost_category_id": f.a.categories()["CONS"], "amount_cents": 1_000_000}}}
		return financeRegressionCall{method: "PUT", path: path, body: body, status: http.StatusOK,
			denied: financeRegressionNoWrite(),
			verify: func() {
				b, _ := f.a.fin.do("GET", path, nil, http.StatusOK)["budget"].(map[string]any)
				if b == nil || i64(b["total_cents"]) != 1_000_000 || b["status"] != "draft" {
					f.t.Fatalf("budget della richiesta: %v", b)
				}
			}}
	}},
	{route: "DELETE /api/v1/demand/requests/{ref}/budget", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key, id := f.draftBudget()
		path := "/api/v1/demand/requests/" + key + "/budget?fiscal_year_id=" + f.a.fy
		return financeRegressionCall{method: "DELETE", path: path, status: http.StatusNoContent,
			denied: financeRegressionNoWrite(),
			verify: func() { f.a.fin.do("GET", "/api/v1/finance/budgets/"+id, nil, http.StatusNotFound) }}
	}},
	{route: "POST /api/v1/finance/budgets/{id}/submit", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, id := f.draftBudget()
		return financeRegressionCall{method: "POST", path: "/api/v1/finance/budgets/" + id + "/submit", status: http.StatusOK,
			denied: financeRegressionNoWrite(),
			verify: func() {
				if b := f.budgetOf(id); b["status"] != "submitted" || b["approval_request_id"] == nil {
					f.t.Fatalf("budget inviato: %v", b)
				}
			}}
	}},
	{route: "DELETE /api/v1/finance/budgets/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		_, id := f.draftBudget()
		return financeRegressionCall{method: "DELETE", path: "/api/v1/finance/budgets/" + id, status: http.StatusNoContent,
			denied: financeRegressionNoWrite(),
			verify: func() { f.a.fin.do("GET", "/api/v1/finance/budgets/"+id, nil, http.StatusNotFound) }}
	}},
	{route: "PUT /api/v1/finance/budgets/{id}/allocation", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		period, ids := f.base()
		key, elID := f.a.request(f.name("Richiesta con nodo"))
		node := f.a.alloc(f.a.dev, period, ids["dev"], map[string]any{"element_id": elID, "amount_cents": 3_000_000}, http.StatusCreated)["id"].(string)
		b := f.a.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": f.a.fy, "allocation_id": node,
			"lines": []map[string]any{{"cost_category_id": f.a.categories()["CONS"], "amount_cents": 1_000_000}}}, http.StatusCreated)
		id := b["id"].(string)
		if f.budgetOf(id)["allocation_id"] != node {
			f.t.Fatal("il budget doveva partire collegato al nodo")
		}
		// Chi può scollega il budget; chi non può lo lascia collegato.
		return financeRegressionCall{method: "PUT", path: "/api/v1/finance/budgets/" + id + "/allocation", body: map[string]any{"allocation_id": nil},
			status: http.StatusOK, denied: financeRegressionNoWrite(),
			verify: func() {
				if got := f.budgetOf(id)["allocation_id"]; got != nil {
					f.t.Fatalf("budget ancora collegato: %v", got)
				}
			}}
	}},
	{route: "PUT /api/v1/approvals/steps/{id}/approved-amount", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		key, id := f.draftBudget()
		f.a.fin.do("POST", "/api/v1/finance/budgets/"+id+"/submit", nil, http.StatusOK)
		step := passoAttivo(f.t, f.a.sponsor, key)["id"].(string)
		return financeRegressionCall{method: "PUT", path: "/api/v1/approvals/steps/" + step + "/approved-amount", body: map[string]any{"approved_cents": 600_000, "reason": "Prima parte"},
			status: http.StatusOK, who: "sponsor", denied: []financeRegressionDenial{{who: "fin"}, {who: "team"}, {who: "auditor"}},
			verify: func() {
				if b := f.budgetOf(id); i64(b["approved_target_cents"]) != 600_000 || i64(b["total_cents"]) != 1_000_000 {
					f.t.Fatalf("importo approvato indicato: %v", b)
				}
			}}
	}},
}

func TestRegressionFinanceBudgetAllowed(t *testing.T) {
	financeRegressionAllowed(t, financeRegressionBudgetCases)
}
func TestRegressionFinanceBudgetDenied(t *testing.T) {
	financeRegressionDenied(t, financeRegressionBudgetCases)
}
func TestRegressionFinanceBudgetIsolated(t *testing.T) {
	financeRegressionIsolated(t, financeRegressionBudgetCases)
}
