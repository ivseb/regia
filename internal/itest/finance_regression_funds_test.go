//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Fondi per i progetti, periodi di sblocco e soldi promessi: li decide chi gestisce il budget.

func (f *financeRegressionEnv) fund(name string) string {
	return f.a.fin.do("POST", "/api/v1/budget/funds", map[string]any{"name": f.name(name)}, http.StatusCreated)["id"].(string)
}

// promise è un budget approvato, pagato dal Marketing, che promette 10.000 € per il 2027.
func (f *financeRegressionEnv) promise() (id string) {
	f.t.Helper()
	_, ids := f.base()
	key, _ := f.a.request(f.name("Richiesta su due anni"))
	b := f.a.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": f.a.fy, "allocation_id": ids["mkt"],
		"lines": []map[string]any{{"cost_category_id": f.a.categories()["CONS"], "amount_cents": 100_000,
			"later": []map[string]any{{"offset": 1, "amount_cents": 1_000_000}}}}}, http.StatusCreated)
	f.a.approveBudget(key, b["id"].(string))
	if err := testDB.Owner.QueryRow(f.t.Context(), `select id::text from budget_promises where budget_id = $1`, b["id"]).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *financeRegressionEnv) promiseStatus(id, want string) {
	f.t.Helper()
	var got string
	if err := testDB.Owner.QueryRow(f.t.Context(), `select status from budget_promises where id = $1`, id).Scan(&got); err != nil || got != want {
		f.t.Fatalf("promessa: %s (%v), atteso %s", got, err, want)
	}
}

var financeRegressionFundDenied = []financeRegressionDenial{{who: "area"}, {who: "dev"}, {who: "team"}, {who: "sponsor"}, {who: "auditor"}}

var financeRegressionFundCases = []financeRegressionCase{
	{route: "POST /api/v1/budget/funds", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/funds", body: map[string]any{"name": f.name("Fondo nuovo"), "propose_over_cents": 5_000_000},
			status: http.StatusCreated, denied: financeRegressionFundDenied, foreign: http.StatusCreated}
	}},
	{route: "PUT /api/v1/budget/funds/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		id := f.fund("Fondo da cambiare")
		return financeRegressionCall{method: "PUT", path: "/api/v1/budget/funds/" + id, body: map[string]any{"name": f.name("Fondo cambiato")},
			status: http.StatusNoContent, denied: financeRegressionFundDenied}
	}},
	{route: "DELETE /api/v1/budget/funds/{id}", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		return financeRegressionCall{method: "DELETE", path: "/api/v1/budget/funds/" + f.fund("Fondo da togliere"), status: http.StatusNoContent, denied: financeRegressionFundDenied}
	}},
	{route: "PUT /api/v1/budget/fiscal-years/{id}/release-periods", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		year, first := f.year()
		return financeRegressionCall{method: "PUT", path: "/api/v1/budget/fiscal-years/" + year + "/release-periods",
			body:   map[string]any{"periods": []map[string]any{{"starts_on": first["start_date"], "ends_on": first["end_date"]}}},
			status: http.StatusOK, denied: financeRegressionFundDenied}
	}},
	{route: "POST /api/v1/budget/promises/{id}/remove", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		id := f.promise()
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/promises/" + id + "/remove", body: map[string]any{"note": "Il lavoro si ferma"},
			status: http.StatusNoContent, denied: financeRegressionFundDenied, verify: func() { f.promiseStatus(id, "removed") }}
	}},
	{route: "POST /api/v1/budget/promises/{id}/restore", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		id := f.promise()
		f.a.fin.do("POST", "/api/v1/budget/promises/"+id+"/remove", nil, http.StatusNoContent)
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/promises/" + id + "/restore", status: http.StatusNoContent,
			denied: financeRegressionFundDenied, verify: func() { f.promiseStatus(id, "promised") }}
	}},
	{route: "POST /api/v1/budget/promises/{id}/confirm", prepare: func(f *financeRegressionEnv) financeRegressionCall {
		id := f.promise()
		if f.next == "" {
			f.next = f.a.periods(f.a.fiscalYear("2027", "2027-01-01", "2027-12-31", 0))[0]["id"].(string)
			f.a.fin.do("PUT", "/api/v1/budget/periods/"+f.next+"/areas", map[string]any{"envelope_cents": 90_000_000,
				"areas": []map[string]any{{"org_unit_id": f.a.marketing, "amount_cents": 20_000_000}}}, http.StatusOK)
		}
		return financeRegressionCall{method: "POST", path: "/api/v1/budget/promises/" + id + "/confirm", status: http.StatusNoContent,
			denied: financeRegressionFundDenied, verify: func() { f.promiseStatus(id, "confirmed") }}
	}},
}

func TestRegressionFinanceFundsAllowed(t *testing.T) {
	financeRegressionAllowed(t, financeRegressionFundCases)
}

func TestRegressionFinanceFundsDenied(t *testing.T) {
	financeRegressionDenied(t, financeRegressionFundCases)
}

func TestRegressionFinanceFundsIsolated(t *testing.T) {
	financeRegressionIsolated(t, financeRegressionFundCases)
}
