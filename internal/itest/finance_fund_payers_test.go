//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// Il fondo paga il primo anno. Nel secondo possono esserci sia una sua promessa sia un budget già approvato del reparto.
func (e *fundEnv) fundedYears(promised, second int64) (request, period, approved string) {
	e.t.Helper()
	key, id := e.requestWithUnit("App", e.dsv)
	first := e.ask(key, "save", 20_000_000, promised, http.StatusOK)
	e.approveBudget(key, asObj(first["budget"])["id"].(string))
	e.fy = e.fiscalYear("2099", "2099-01-01", "2099-12-31", 0)
	period = e.periods(e.fy)[0]["id"].(string)
	e.fin.do("PUT", "/api/v1/budget/periods/"+period+"/areas", map[string]any{"envelope_cents": 120_000_000, "assign": true,
		"areas": []map[string]any{{"fund_id": e.fund, "amount_cents": 90_000_000}, {"org_unit_id": e.it, "amount_cents": 30_000_000}}}, http.StatusOK)
	b := e.ask(key, "save", second, 0, http.StatusOK)
	approved = asObj(b["budget"])["id"].(string)
	e.approveBudget(key, approved)
	return id, period, approved
}

func TestPromiseCannotReassignApprovedBudget(t *testing.T) {
	e := newFundEnv(t, "mix")
	_, p, id := e.fundedYears(15_000_000, 3_000_000)
	promise := asObj(asList(e.overview(p)["promises"])[0])
	r := e.fin.do("POST", "/api/v1/budget/promises/"+promise["id"].(string)+"/confirm", nil, http.StatusUnprocessableEntity)
	if r["code"] != "validation.finance.promise_payer_mismatch" {
		t.Fatalf("manca il motivo del blocco: %v", r)
	}
	fund := asObj(asList(e.overview(p)["funds"])[0])
	if i64(fund["given_cents"]) != 0 || i64(fund["promised_cents"]) != 15_000_000 {
		t.Fatalf("la promessa deve restare aperta: %v", fund)
	}
	b := e.fin.do("GET", "/api/v1/finance/budgets/"+id, nil, http.StatusOK)
	if b["status"] != "approved" || b["payer"] != "Direzione IT" || i64(b["total_cents"]) != 3_000_000 {
		t.Fatalf("il budget del reparto deve restare approvato: %v", b)
	}
}

func TestPromiseIncreasesBudgetOfSameFund(t *testing.T) {
	e := newFundEnv(t, "sum")
	_, p, _ := e.fundedYears(15_000_000, 6_000_000)
	promise := asObj(asList(e.overview(p)["promises"])[0])
	e.fin.do("POST", "/api/v1/budget/promises/"+promise["id"].(string)+"/confirm", nil, http.StatusNoContent)
	fund := asObj(asList(e.overview(p)["funds"])[0])
	if i64(fund["given_cents"]) != 21_000_000 || i64(fund["promised_cents"]) != 0 {
		t.Fatalf("i due importi sullo stesso fondo si sommano: %v", fund)
	}
}

func TestInstallmentsFollowPayerOfYear(t *testing.T) {
	e := newFundEnv(t, "own")
	first := e.fy
	id, _, _ := e.fundedYears(0, 3_000_000)
	prj := e.project(id)
	e.releasePeriods(first, "", "2098-01-01/2098-01-31")
	e.releasePeriods(e.fy, "", "2099-01-01/2099-01-31")
	url := prj + "/money/" + e.fy
	e.team.do("PUT", url, map[string]any{"installments": []map[string]any{{"position": 1, "amount_cents": 2_000_000}}}, http.StatusForbidden)
	e.team.do("POST", url+"/release", map[string]any{"position": 1}, http.StatusForbidden)
	years := asList(e.team.do("GET", prj+"/money", nil, http.StatusOK)["years"])
	if len(years) != 2 || asObj(years[0])["can_release"] != true || asObj(years[1])["can_release"] != false {
		t.Fatalf("il fondo paga solo il primo anno: %v", years)
	}
	e.team.do("POST", prj+"/money/"+first+"/release", map[string]any{"position": 1}, http.StatusOK)
	e.fin.do("POST", url+"/release", map[string]any{"position": 1}, http.StatusOK)
}

// La rata è unica per progetto ed esercizio. Se copre anche i soldi del reparto va in carico a Finanza.
func TestInstallmentsWithMultiplePayers(t *testing.T) {
	e := newFundEnv(t, "pay")
	year := time.Now().UTC().Year()
	start, end := fmt.Sprintf("%d-01-01", year), fmt.Sprintf("%d-12-31", year)
	e.fy = e.fiscalYear(fmt.Sprint(year), start, end, 0)
	period := e.periods(e.fy)[0]["id"].(string)
	e.fin.do("PUT", "/api/v1/budget/periods/"+period+"/areas", map[string]any{"envelope_cents": 120_000_000, "assign": true,
		"areas": []map[string]any{{"fund_id": e.fund, "amount_cents": 90_000_000}, {"org_unit_id": e.it, "amount_cents": 30_000_000}}}, http.StatusOK)
	key, id := e.request("App cliente")
	e.approveBudget(key, asObj(e.ask(key, "save", 20_000_000, 0, http.StatusOK)["budget"])["id"].(string))
	prj := e.project(id)
	other, second := e.requestWithUnit("App reparto", e.dsv)
	e.approveBudget(other, asObj(e.ask(other, "save", 3_000_000, 0, http.StatusOK)["budget"])["id"].(string))
	e.sql("insert into project_requests (tenant_id, project_id, request_id) values ($1,$2,$3)", e.tenantID, e.projectOf(id), second)
	e.releasePeriods(e.fy, "", start+"/"+end)
	due := func(u *user) bool {
		for _, it := range asList(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["requests"]) {
			if asObj(it)["kind"] == "installment_due" {
				return true
			}
		}
		return false
	}
	if due(e.team) || !due(e.fin) {
		t.Fatal("la rata per due pagatori deve comparire tra le attività di Finanza")
	}
	if got := e.team.do("GET", prj+"/money", nil, http.StatusOK); got["can_release"] != false || got["check"] != nil {
		t.Fatalf("il responsabile del fondo non deve sbloccare le rate miste: %v", got)
	}
	url := prj + "/money/" + e.fy + "/release"
	e.team.do("POST", url, map[string]any{"position": 1}, http.StatusForbidden)
	e.fin.do("POST", url, map[string]any{"position": 1}, http.StatusOK)
}

// Gli amministratori possono gestire il budget, ma un progetto senza stanziamenti
// non ha rate da modificare o sbloccare.
func TestUnfundedProjectInstallments(t *testing.T) {
	e := newFundEnv(t, "unfunded")
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "App cliente", "template": "mixed"}, http.StatusCreated)
	url := "/api/v1/projects/" + project["id"].(string) + "/money/" + e.fy
	e.admin.do("PUT", url, map[string]any{"installments": []any{}}, http.StatusNotFound)
	e.admin.do("POST", url+"/release", map[string]any{"position": 1}, http.StatusNotFound)
}
