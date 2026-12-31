//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// La tabella «Aree» si salva tutta insieme: finché non si assegna è una bozza della finanza, poi chi guida un'area lo sa
// e divide tra le unità che ha sotto.
func TestAreasDraftAssignAndDivide(t *testing.T) {
	e := newBudgetEnv(t, "aree")
	period := e.periods(e.fiscalYear("2099", "2099-01-01", "2099-12-31", 0))[0]["id"].(string)
	save := func(u *user, body map[string]any, want int) map[string]any {
		t.Helper()
		return u.do("PUT", "/api/v1/budget/periods/"+period+"/areas", body, want)
	}
	area := func(unit string, cents int64) map[string]any {
		return map[string]any{"org_unit_id": unit, "amount_cents": cents}
	}

	// L'ordine in cui arrivano le righe non conta: i reparti finiscono sotto la loro divisione.
	r := save(e.fin, map[string]any{"envelope_cents": 100_000_000, "areas": []any{
		area(e.dsv, 15_000_000), area(e.it, 40_000_000), area(e.marketing, 20_000_000), area(e.dinf, 0)}}, http.StatusOK)
	if asObj(r["period"])["status"] != "planning" || len(asList(r["notified"])) != 0 {
		t.Fatalf("una bozza non avvisa nessuno: %v", r)
	}
	tree := e.tree(e.fin, period)
	if len(tree) != 4 || tree["Sviluppo"]["parent_id"] != tree["Direzione IT"]["id"] || num(tree["Direzione IT"]["reserve_cents"]) != 25_000_000 {
		t.Fatalf("albero della bozza: %v", tree)
	}
	if len(e.tree(e.area, period)) != 0 {
		t.Fatal("la bozza la vede solo la finanza")
	}
	save(e.area, map[string]any{"areas": []any{area(e.dsv, 1)}}, http.StatusForbidden)

	// Budget e aree si riducono insieme anche se, a metà strada, i conti non tornerebbero.
	save(e.fin, map[string]any{"envelope_cents": 50_000_000, "areas": []any{area(e.it, 30_000_000), area(e.marketing, 20_000_000)}}, http.StatusOK)
	// Se invece non tornano alla fine non cambia nulla.
	if got := save(e.fin, map[string]any{"areas": []any{area(e.it, 10_000_000), area(e.marketing, 1)}}, http.StatusUnprocessableEntity); got["code"] != "validation.finance.children_exceed" {
		t.Fatalf("reparti oltre la divisione: %v", got)
	}
	if num(e.tree(e.fin, period)["Marketing"]["allocated_cents"]) != 20_000_000 {
		t.Fatal("un salvataggio rifiutato non lascia metà delle modifiche")
	}

	r = save(e.fin, map[string]any{"assign": true}, http.StatusOK)
	if asObj(r["period"])["status"] != "open" || len(asList(r["notified"])) != 3 {
		t.Fatalf("assegnazione: %v", r)
	}
	got := e.eventi(e.area, "area_assigned")
	if len(got) != 1 || num(got[0]["amount_cents"]) != 30_000_000 || got[0]["node"] != "Direzione IT" {
		t.Fatalf("avviso a chi guida la divisione: %v", got)
	}

	// Chi guida la divisione divide tra i suoi reparti, e solo lì.
	save(e.area, map[string]any{"areas": []any{area(e.dsv, 15_000_000), area(e.dinf, 10_000_000)}}, http.StatusOK)
	if got := e.eventi(e.infra, "area_assigned"); len(got) != 1 || num(got[0]["amount_cents"]) != 10_000_000 {
		t.Fatalf("avviso al reparto: %v", got)
	}
	if len(e.eventi(e.dev, "area_assigned")) != 1 {
		t.Fatal("chi non cambia importo non riceve un secondo avviso")
	}
	save(e.area, map[string]any{"areas": []any{area(e.marketing, 30_000_000)}}, http.StatusForbidden)
	save(e.area, map[string]any{"areas": []any{area(e.it, 40_000_000)}}, http.StatusForbidden)
	save(e.area, map[string]any{"envelope_cents": 60_000_000}, http.StatusForbidden)
}

// A budget assegnato togliere più della soglia resta uno spostamento da approvare, anche dalla tabella.
func TestAreasKeepThresholdOnceAssigned(t *testing.T) {
	e := newBudgetEnv(t, "arso")
	period, ids := e.baseTree()
	e.fin.do("PUT", "/api/v1/budget/settings", map[string]any{"transfer_threshold_cents": 1_000_000}, http.StatusOK)
	got := e.fin.do("PUT", "/api/v1/budget/periods/"+period+"/areas", map[string]any{"areas": []any{
		map[string]any{"allocation_id": ids["mkt"], "amount_cents": 10_000_000}}}, http.StatusUnprocessableEntity)
	if got["code"] != "validation.finance.over_threshold" {
		t.Fatalf("oltre la soglia: %v", got)
	}
	e.fin.do("PUT", "/api/v1/budget/periods/"+period+"/areas", map[string]any{"areas": []any{
		map[string]any{"allocation_id": ids["mkt"], "amount_cents": 19_500_000, "nature": "opex"}}}, http.StatusOK)
	if n := e.tree(e.fin, period)["Marketing"]; n["nature"] != "opex" || num(n["allocated_cents"]) != 19_500_000 {
		t.Fatalf("importo e tipo di spesa: %v", n)
	}
}

// Finché nessuno ha usato i soldi dell'anno la finanza può rifare la divisione, se lo chiede; dopo si sposta con le regole di sempre.
func TestAreasRedivideUnusedYear(t *testing.T) {
	e := newBudgetEnv(t, "arrd")
	period, ids := e.baseTree()
	e.fin.do("PUT", "/api/v1/budget/settings", map[string]any{"transfer_threshold_cents": 1_000_000}, http.StatusOK)
	fund := e.fin.do("POST", "/api/v1/budget/funds", map[string]any{"name": "Fondo progetti"}, http.StatusCreated)["id"].(string)
	path := "/api/v1/budget/periods/" + period
	unused := func() bool { return e.fin.do("GET", path+"/funds", nil, http.StatusOK)["unused"] == true }
	redivide := func(u *user, amount, want int) map[string]any {
		t.Helper()
		return u.do("PUT", path+"/areas", map[string]any{"redivide": true, "areas": []any{map[string]any{"allocation_id": ids["mkt"], "amount_cents": amount}}}, want)
	}
	if !unused() {
		t.Fatal("nessuno ha ancora usato i soldi")
	}
	redivide(e.area, 5_000_000, http.StatusForbidden)
	redivide(e.fin, 5_000_000, http.StatusOK)
	if n := e.tree(e.fin, period)["Marketing"]; num(n["allocated_cents"]) != 5_000_000 {
		t.Fatalf("divisione rifatta: %v", n)
	}
	// Uno spostamento, anche verso un fondo che non ha ancora soldi, è già un uso dell'anno.
	move := map[string]any{"from_allocation_id": ids["mkt"], "to_fund_id": fund, "amount_cents": 500_000}
	e.area.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": ids["it"], "to_fund_id": fund, "amount_cents": 500_000}, http.StatusForbidden)
	e.fin.do("POST", "/api/v1/budget/transfers", move, http.StatusCreated)
	if n := e.tree(e.fin, period)["Fondo progetti"]; num(n["allocated_cents"]) != 500_000 {
		t.Fatalf("il fondo riceve: %v", n)
	}
	if got := redivide(e.fin, 1_000_000, http.StatusUnprocessableEntity); unused() || got["code"] != "validation.finance.year_in_use" {
		t.Fatalf("anno già usato: %v", got)
	}
}

// Chi riceve il budget di un'area con reparti sotto lo trova in «Da fare», e può anche lasciarlo intero.
func TestAreaBudgetInTodo(t *testing.T) {
	e := newBudgetEnv(t, "arda")
	period := e.periods(e.fiscalYear("2099", "2099-01-01", "2099-12-31", 0))[0]["id"].(string)
	e.fin.do("PUT", "/api/v1/budget/periods/"+period+"/areas", map[string]any{"envelope_cents": 50_000_000, "assign": true, "areas": []any{
		map[string]any{"org_unit_id": e.it, "amount_cents": 40_000_000}, map[string]any{"org_unit_id": e.marketing, "amount_cents": 1_000_000}}}, http.StatusOK)
	voci := func(u *user) (out []map[string]any) {
		for _, it := range asList(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["requests"]) {
			if m := asObj(it); m["kind"] == "area_budget" {
				out = append(out, m)
			}
		}
		return out
	}
	got := voci(e.area)
	if len(got) != 1 || got[0]["title"] != "Direzione IT" || num(got[0]["amount_cents"]) != 40_000_000 || got[0]["context_id"] != period {
		t.Fatalf("budget da dividere: %v", got)
	}
	if len(voci(e.mk)) != 0 {
		t.Fatal("un'area senza unità sotto non ha niente da dividere")
	}
	e.area.do("POST", "/api/v1/notifications/"+got[0]["id"].(string)+"/read", nil, http.StatusNoContent)
	if len(voci(e.area)) != 0 {
		t.Fatal("chi non divide toglie la voce segnandola come letta")
	}
}

// Chi guida un'area chiede altri soldi a chi sta sopra: il reparto alla sua divisione, la divisione alla finanza.
func TestAskMoreMoneyGoesUp(t *testing.T) {
	e := newBudgetEnv(t, "chie")
	period, ids := e.baseTree()
	ask := func(u *user, node string, want int) map[string]any {
		t.Helper()
		return u.do("POST", "/api/v1/budget/allocations/"+node+"/ask", map[string]any{"amount_cents": 5_000_000, "reason": "L'app costa di più"}, want)
	}
	if r := ask(e.dev, ids["dev"], http.StatusCreated); r["status"] != "pending" {
		t.Fatalf("la richiesta aspetta una decisione: %v", r)
	}
	if e.allocated(period, "Sviluppo") != 15_000_000 {
		t.Fatal("prima del sì gli importi non cambiano")
	}
	e.decideInbox(e.area, "Spostamento di budget", "approved")
	if e.allocated(period, "Sviluppo") != 20_000_000 || e.allocated(period, "Direzione IT") != 40_000_000 {
		t.Fatal("i soldi vengono da ciò che la divisione non aveva diviso")
	}
	ask(e.area, ids["it"], http.StatusCreated)
	e.decideInbox(e.fin, "Spostamento di budget", "approved")
	if e.allocated(period, "Direzione IT") != 45_000_000 {
		t.Fatal("la finanza dà alla divisione ciò che non era assegnato")
	}
	ask(e.mk, ids["dev"], http.StatusNotFound) // l'area di un altro non la si vede
	ask(e.dev, ids["it"], http.StatusNotFound)
}
