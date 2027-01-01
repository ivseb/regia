//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// runningProject è un progetto con il piano approvato, pagato dal fondo: now quest'anno, later il prossimo.
func (e *fundEnv) runningProject(now, later int64) (key, id, prj string) {
	e.t.Helper()
	key, id = e.requestWithUnit("App cliente", e.dsv)
	e.signBudget(key, asObj(e.ask(key, "send", now, later, http.StatusOK)["budget"])["id"].(string))
	prj = e.project(id)
	e.sql(`update project_requests set carries_request_scope = true where request_id = $1`, id)
	e.role(e.projectOf(id), "project_manager", e.pm.member)
	e.pm.do("POST", prj+"/items", map[string]any{"kind": "milestone", "title": "Avvio del servizio", "date": "2098-11-30"}, http.StatusCreated)
	e.pm.do("POST", prj+"/baselines", map[string]any{"note": "Piano approvato"}, http.StatusCreated)
	return key, id, prj
}

// wants: chi guida il progetto chiede che valga in tutto cents.
func (e *fundEnv) wants(prj string, cents int64) map[string]any {
	e.t.Helper()
	return e.pm.do("POST", prj+"/change-requests", map[string]any{"title": "Altri soldi", "reason": "Serve il collaudo", "proposed_budget_cents": cents}, http.StatusCreated)
}

// signsIncrease firma la nuova versione del budget, che spetta all'organo del fondo.
func (e *fundEnv) signsIncrease(key, id string) {
	e.t.Helper()
	var version string
	var steps int
	if err := testDB.Owner.QueryRow(e.t.Context(), `select b.id::text, (select count(*) from approval_steps s where s.request_id = b.approval_request_id and s.approver_body_id = $2)
		from budgets b where b.element_id = $1 and b.status = 'submitted'`, id, e.body).Scan(&version, &steps); err != nil || steps != 1 {
		e.t.Fatalf("decide l'organo del fondo: %d %v", steps, err)
	}
	e.signBudget(key, version)
}

// Un progetto pagato dal fondo, a rate e su due anni, chiede altri soldi: li firma l'organo del fondo, la promessa dell'anno
// dopo e la rata già data restano, e se nel fondo non ce ne sono abbastanza la domanda aspetta chi gestisce i budget.
func TestMoreMoneyFromTheFund(t *testing.T) {
	e := newFundEnv(t, "fondopiu")
	key, id, prj := e.runningProject(15_000_000, 10_000_000)
	e.releasePeriods(e.fy, "", "2098-01-15/2098-02-20", "2098-05-01/2098-05-31")
	money := func() (map[string]any, map[string]any) {
		t.Helper()
		m := e.fin.do("GET", prj+"/money", nil, http.StatusOK)
		return m, asObj(asList(m["years"])[0])
	}
	e.team.do("POST", prj+"/money/"+e.fy+"/release", map[string]any{"position": 1}, http.StatusOK)
	_, before := money()

	cr := e.wants(prj, 27_000_000)
	if cr["status"] != "pending" || cr["blocked"] != nil {
		t.Fatalf("la domanda va alla firma: %v", cr)
	}
	e.signsIncrease(key, id)
	m, y := money()
	if i64(m["approved_cents"]) != 27_000_000 || i64(y["assigned_cents"]) != 17_000_000 || i64(asObj(asList(m["years"])[1])["promised_cents"]) != 10_000_000 {
		t.Fatalf("l'aumento è sull'anno in corso e la promessa resta: %v", m)
	}
	if fmt.Sprint(m["payers"]) != "[Fondo progetti]" || i64(y["released_cents"]) != i64(before["released_cents"]) {
		t.Fatalf("paga ancora il fondo e la rata già data resta: %v", y)
	}

	// Nel fondo restano 930.000 €.
	blocked := e.wants(prj, 127_000_000)
	if blocked["status"] != "draft" || asObj(blocked["blocked"])["code"] != "validation.finance.budget_exceeds_allocation" {
		t.Fatalf("senza abbastanza soldi aspetta, con il perché: %v", blocked)
	}
	if td := e.todos(e.fin, "money_ask"); len(td) != 1 || i64(td[0]["amount_cents"]) != 100_000_000 {
		t.Fatalf("la trova chi gestisce i budget: %v", td)
	}
}

// Se le rate dell'anno sono già state date tutte, i soldi approvati dopo ne hanno una loro: chi segue il fondo la trova in «Da
// fare» e la sblocca.
func TestMoreMoneyAfterTheLastInstallment(t *testing.T) {
	e := newFundEnv(t, "fondofine")
	year := time.Now().UTC().Year()
	day := func(d string) string { return fmt.Sprintf("%d-%s", year, d) }
	e.fy = e.fiscalYear(fmt.Sprint(year), day("01-01"), day("12-31"), 0)
	e.fin.do("PUT", "/api/v1/budget/periods/"+e.periods(e.fy)[0]["id"].(string)+"/areas", map[string]any{"envelope_cents": 50_000_000,
		"areas": []map[string]any{{"fund_id": e.fund, "amount_cents": 50_000_000}}}, http.StatusOK)
	key, id, prj := e.runningProject(15_000_000, 0)
	e.releasePeriods(e.fy, "", day("01-01")+"/"+day("12-31"))
	release := func(position int) map[string]any {
		t.Helper()
		return asObj(asList(e.team.do("POST", prj+"/money/"+e.fy+"/release", map[string]any{"position": position}, http.StatusOK)["years"])[0])
	}
	release(1)
	if td := e.todos(e.team, "installment_due"); len(td) != 0 {
		t.Fatalf("data l'unica rata non c'è altro da fare: %v", td)
	}
	e.wants(prj, 17_000_000)
	e.signsIncrease(key, id)
	if td := e.todos(e.team, "installment_due"); len(td) != 1 || i64(td[0]["amount_cents"]) != 2_000_000 {
		t.Fatalf("i soldi nuovi aspettano chi segue il fondo: %v", td)
	}
	if y := release(2); i64(y["released_cents"]) != 17_000_000 || i64(y["missing_cents"]) != 0 {
		t.Fatalf("la rata in più li sblocca: %v", y)
	}
	if td := e.todos(e.team, "installment_due"); len(td) != 0 {
		t.Fatalf("sbloccati, la voce se ne va: %v", td)
	}
}
