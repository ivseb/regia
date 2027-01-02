//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Le soglie guardano i soldi decisi: una richiesta stimata 120.000 € con un budget approvato di 40.000 segue la regola dei
// 40.000, e la regola che legge l'importo fra le condizioni vede lo stesso numero. Senza budget vale la stima massima.
func TestThresholdsFollowDecidedMoney(t *testing.T) {
	e := newBudgetEnv(t, "bsdi")
	e.baseTree()
	e.approvalMode("separate")
	e.requestRules(map[string]any{"when": map[string]any{"amount_lte": 5_000_000}, "steps": []any{stepRole("sponsor")}},
		map[string]any{"when": map[string]any{"if": "amount: <=90000"}, "steps": []any{stepRole("sponsor"), stepRole("demand_manager")}},
		map[string]any{"steps": []any{stepRole("sponsor"), stepRole("demand_manager"), stepRole("pmo")}})
	for _, c := range []struct {
		title  string
		budget int64
		steps  int
	}{{"Poco sotto una stima alta", 4_000_000, 1}, {"Una via di mezzo", 7_000_000, 2}, {"Quanto la stima", 12_000_000, 3}} {
		key, id := e.requestWithUnit(c.title, e.dsv)
		b := e.newBudget(key, e.categories()["CONS"], c.budget, nil)
		if _, err := e.d.Owner.Exec(context.Background(), `update budgets set status = 'approved' where id = $1`, b["id"]); err != nil {
			t.Fatal(err)
		}
		e.forwardUntilPrioritization(id) // stima massima: 120.000 €
		e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
		req := e.approvalRequest(key)
		if got := len(asList(req["steps"])); i64(req["amount_cents"]) != c.budget || got != c.steps {
			t.Errorf("%s: %v e %d passi, attesi %v e %d", c.title, req["amount_cents"], got, c.budget, c.steps)
		}
	}
}
