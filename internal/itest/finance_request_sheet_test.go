//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// openRequest: una richiesta aperta dalla persona indicata, che parte dal reparto dato.
func (e *budgetEnv) openRequest(u *user, title, unit string) (key, id string) {
	e.t.Helper()
	key, id = e.requestWithUnit(title, unit)
	if _, err := e.d.Owner.Exec(context.Background(), `update elements set reporter_id = $2 where id = $1`, id, u.member); err != nil {
		e.t.Fatal(err)
	}
	return key, id
}

// sheetArea: l'area scelta o proposta nel budget di una richiesta.
func sheetArea(t *testing.T, sheet map[string]any) map[string]any {
	t.Helper()
	l := entriesOf(sheet["areas"], "id", sheet["area_id"].(string))
	if len(l) != 1 {
		t.Fatalf("area del budget: %v", sheet)
	}
	return l[0]
}

// Chi ha scritto la richiesta ne scrive anche il budget, vede quanto resta al suo reparto, chiede ciò che manca a chi sta
// sopra e lo manda in approvazione.
func TestRequestBudgetWrittenByRequester(t *testing.T) {
	e := newBudgetEnv(t, "rbwr")
	_, ids := e.baseTree()
	cat := e.categories()["CONS"]
	e.approvedOnArea("App per i clienti", ids["dev"], 11_000_000)
	key, _ := e.openRequest(e.dev, "Accessibilità del portale", e.dsv)
	url := "/api/v1/demand/requests/" + key + "/budget"
	budget := func(cents int64, action string) map[string]any {
		return map[string]any{"fiscal_year_id": e.fy, "allocation_id": ids["dev"], "action": action, "reason": key + " Accessibilità",
			"lines": []any{map[string]any{"cost_category_id": cat, "amount_cents": cents, "note": "Studio esterno"}}}
	}
	sheet := e.dev.do("GET", url, nil, http.StatusOK)
	a := sheetArea(t, sheet)
	if sheet["can_edit"] != true || sheet["budget"] != nil || a["name"] != "Sviluppo" || a["proposed"] != true || a["allocated_cents"] != float64(15_000_000) || a["taken_cents"] != float64(11_000_000) || a["ask_who"] != "area" {
		t.Fatalf("budget da scrivere: %v", sheet)
	}
	if l := asList(a["taken"]); len(l) != 1 || asObj(l[0])["title"] != "App per i clienti" {
		t.Fatalf("chi usa già i soldi: %v", a["taken"])
	}
	// Chi legge soltanto la richiesta non scrive e non vede i soldi delle aree.
	seen := e.mk.do("GET", url, nil, http.StatusOK)
	if seen["can_edit"] != false || len(asList(seen["areas"])) != 0 {
		t.Fatalf("chi legge soltanto: %v", seen)
	}
	e.mk.do("PUT", url, budget(100, "save"), http.StatusForbidden)
	// Non sceglie l'area di un altro.
	other := budget(100, "save")
	other["allocation_id"] = ids["mkt"]
	e.dev.do("PUT", url, other, http.StatusUnprocessableEntity)

	e.dev.do("PUT", url, budget(6_000_000, "send"), http.StatusUnprocessableEntity)
	sheet = e.dev.do("PUT", url, budget(6_000_000, "ask"), http.StatusOK)
	if a = sheetArea(t, sheet); a["asked_cents"] != float64(2_000_000) || asObj(sheet["budget"])["status"] != "draft" {
		t.Fatalf("chiesto ciò che manca: %v", sheet)
	}
	e.dev.do("PUT", url, budget(6_000_000, "ask"), http.StatusUnprocessableEntity)
	e.decideInbox(e.area, "Spostamento di budget", "approved")
	sheet = e.dev.do("PUT", url, budget(6_000_000, "send"), http.StatusOK)
	if b := asObj(sheet["budget"]); b["status"] != "submitted" || b["total_cents"] != float64(6_000_000) {
		t.Fatalf("mandato in approvazione: %v", b)
	}
	e.dev.do("PUT", url, budget(100, "save"), http.StatusUnprocessableEntity)
}

// Senza regole di approvazione chi segue la finanza approva inviando; chi ha scritto la richiesta no: decide la finanza.
func TestRequestBudgetWithoutRulesGoesToFinance(t *testing.T) {
	e := newBudgetEnv(t, "rbnr")
	_, ids := e.baseTree()
	if _, err := e.d.Owner.Exec(context.Background(), `update approval_policies set active = false where stage = '@budget' and tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	key, _ := e.openRequest(e.dev, "Nuovo archivio", e.dsv)
	url := "/api/v1/demand/requests/" + key + "/budget"
	body := map[string]any{"fiscal_year_id": e.fy, "allocation_id": ids["dev"], "action": "send",
		"lines": []any{map[string]any{"cost_category_id": e.categories()["CONS"], "amount_cents": 1_000_000}}}
	if b := asObj(e.dev.do("PUT", url, body, http.StatusOK)["budget"]); b["status"] != "submitted" {
		t.Fatalf("aspetta la finanza: %v", b)
	}
	if l := asList(e.dev.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"]); len(l) != 0 {
		t.Fatalf("non se lo approva da sé: %v", l)
	}
	e.decideInbox(e.fin, "Budget 2026 · v1", "approved")
	if s := e.dev.do("GET", url, nil, http.StatusOK); s["approved_cents"] != float64(1_000_000) {
		t.Fatalf("approvato dalla finanza: %v", s)
	}
}

// Una bozza si corregge tenendo mese e centro di costo delle voci, e si elimina.
func TestRequestBudgetKeepsLineDetails(t *testing.T) {
	e := newBudgetEnv(t, "rbkd")
	e.baseTree()
	cat := e.categories()["CONS"]
	key, _ := e.openRequest(e.dev, "Portale fornitori", e.dsv)
	url := "/api/v1/demand/requests/" + key + "/budget"
	e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": e.fy, "lines": []any{
		map[string]any{"cost_category_id": cat, "amount_cents": 500_000, "period": "2026-03", "org_unit_id": e.dsv}}}, http.StatusCreated)
	l := asObj(asList(asObj(e.dev.do("GET", url, nil, http.StatusOK)["budget"])["lines"])[0])
	saved := e.dev.do("PUT", url, map[string]any{"fiscal_year_id": e.fy, "lines": []any{map[string]any{"id": l["id"], "cost_category_id": cat, "amount_cents": 700_000}}}, http.StatusOK)
	got := asObj(asList(asObj(saved["budget"])["lines"])[0])
	if got["period"] != "2026-03-01" || got["org_unit_id"] != e.dsv || got["amount_cents"] != float64(700_000) {
		t.Fatalf("voce corretta: %v", got)
	}
	e.mk.do("DELETE", url+"?fiscal_year_id="+e.fy, nil, http.StatusForbidden)
	e.dev.do("DELETE", url+"?fiscal_year_id="+e.fy, nil, http.StatusNoContent)
	if s := e.dev.do("GET", url, nil, http.StatusOK); s["budget"] != nil {
		t.Fatalf("bozza eliminata: %v", s)
	}
}

// Un lavoro che ha speso più del suo budget ha già preso quei soldi all'area: non si possono approvare a un altro.
func TestRequestBudgetCountsOverspending(t *testing.T) {
	e := newBudgetEnv(t, "rbov")
	_, ids := e.baseTree()
	_, id := e.approvedOnArea("App per i clienti", ids["dev"], 11_000_000)
	e.speso(id, 14_000_000)
	key, _ := e.openRequest(e.dev, "Accessibilità", e.dsv)
	url := "/api/v1/demand/requests/" + key + "/budget"
	if a := sheetArea(t, e.dev.do("GET", url, nil, http.StatusOK)); a["taken_cents"] != float64(14_000_000) {
		t.Fatalf("preso dagli altri: %v", a)
	}
	body := map[string]any{"fiscal_year_id": e.fy, "allocation_id": ids["dev"], "action": "send",
		"lines": []any{map[string]any{"cost_category_id": e.categories()["CONS"], "amount_cents": 2_000_000}}}
	if r := e.dev.do("PUT", url, body, http.StatusUnprocessableEntity); r["code"] != "validation.finance.budget_exceeds_allocation" {
		t.Fatalf("supera ciò che resta: %v", r)
	}
	body["lines"] = []any{map[string]any{"cost_category_id": e.categories()["CONS"], "amount_cents": 1_000_000}}
	e.dev.do("PUT", url, body, http.StatusOK)
}

// La richiesta e il progetto che la realizza mostrano gli stessi soldi: budget sulla richiesta, fatture sul progetto.
func TestRequestAndProjectShowSameMoney(t *testing.T) {
	e := newBudgetEnv(t, "rbsm")
	_, ids := e.baseTree()
	key, id := e.approvedOnArea("App per i clienti", ids["dev"], 5_000_000)
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "App per i clienti", "template": "mixed"}, http.StatusCreated)
	ctx := context.Background()
	if _, err := e.d.Owner.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, e.tenantID, p["id"], id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.Owner.Exec(ctx, `update ext_demand set estimate_low_cents = 4000000, estimate_high_cents = 6000000 where element_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	e.speso(p["id"].(string), 2_000_000)
	req := e.fin.do("GET", "/api/v1/demand/requests/"+key+"/finance", nil, http.StatusOK)
	prj := e.fin.do("GET", "/api/v1/demand/requests/"+p["key"].(string)+"/finance", nil, http.StatusOK)
	for _, f := range []string{"estimate_low_cents", "estimate_high_cents", "approved_cents", "actual_cents", "committed_cents"} {
		if req[f] != prj[f] {
			t.Errorf("%s: richiesta %v, progetto %v", f, req[f], prj[f])
		}
	}
	if req["approved_cents"] != float64(5_000_000) || req["actual_cents"] != float64(2_000_000) || req["estimate_high_cents"] != float64(6_000_000) {
		t.Fatalf("soldi del lavoro: %v", req)
	}
}

// L'andamento del progetto rispetto al piano conta il budget della richiesta, le fatture di tutto il lavoro e i work package;
// chi lavora nel progetto senza vederne il budget non legge i soldi da nessuna strada.
func TestProjectValueCountsWholeWork(t *testing.T) {
	e := newBudgetEnv(t, "rbev")
	_, ids := e.baseTree()
	_, id := e.approvedOnArea("App per i clienti", ids["dev"], 5_000_000)
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "App per i clienti", "template": "mixed"}, http.StatusCreated)
	if _, err := e.d.Owner.Exec(context.Background(), `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, e.tenantID, p["id"], id); err != nil {
		t.Fatal(err)
	}
	e.speso(id, 1_000_000)
	e.speso(p["id"].(string), 2_000_000)
	url := "/api/v1/demand/requests/" + p["key"].(string)
	got := e.fin.do("PUT", url+"/ev", map[string]any{"ev_enabled": true, "ev_method": "percent_complete", "percent_complete": 50}, http.StatusOK)
	last := asObj(got["latest"])
	if got["bac_cents"] != float64(5_000_000) || last["ev_cents"] != float64(2_500_000) || last["ac_cents"] != float64(3_000_000) {
		t.Fatalf("andamento del progetto: %v", got)
	}
	// La previsione a finire è del lavoro: la richiesta e il progetto dicono la stessa.
	for _, ref := range []string{id, p["key"].(string)} {
		if tot := e.fin.do("GET", "/api/v1/demand/requests/"+ref+"/finance", nil, http.StatusOK); tot["forecast_cents"] != float64(6_000_000) {
			t.Fatalf("previsione a finire di %s: %v", ref, tot["forecast_cents"])
		}
	}
}

// I soldi di un progetto li legge chi ne vede il budget: chi vede soltanto il progetto non ci arriva passando da un'altra rotta.
func TestProjectMoneyFollowsBudgetVisibility(t *testing.T) {
	e := newBudgetEnv(t, "rbpv")
	e.baseTree()
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Trasloco della sede", "template": "mixed"}, http.StatusCreated)
	e.speso(p["id"].(string), 2_000_000)
	e.team.do("GET", "/api/v1/projects/"+p["key"].(string)+"/overview", nil, http.StatusOK)
	for _, path := range []string{"/ev", "/finance", "/budget"} {
		e.team.do("GET", "/api/v1/demand/requests/"+p["key"].(string)+path, nil, http.StatusForbidden)
		e.fin.do("GET", "/api/v1/demand/requests/"+p["key"].(string)+path, nil, http.StatusOK)
	}
}
