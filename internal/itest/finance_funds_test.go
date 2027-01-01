//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// approveBudget invia il budget e ne fa approvare ogni passo.
func (e *budgetEnv) approveBudget(key, budget string) {
	e.t.Helper()
	e.fin.do("POST", "/api/v1/finance/budgets/"+budget+"/submit", nil, http.StatusOK)
	e.signBudget(key, budget)
}

// signBudget approva ogni passo di un budget già inviato.
func (e *budgetEnv) signBudget(key, budget string) {
	e.t.Helper()
	for range 6 {
		done := true
		for _, a := range asList(e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"]) {
			for _, st := range asList(asObj(a)["steps"]) {
				if m := asObj(st); asObj(a)["subject"] == "budget" && asObj(a)["status"] == "pending" && m["decision"] == "pending" && done {
					e.admin.do("POST", "/api/v1/approvals/steps/"+m["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "Approvato"}, http.StatusNoContent)
					done = false
				}
			}
		}
		if done {
			break
		}
	}
	if b := e.fin.do("GET", "/api/v1/finance/budgets/"+budget, nil, http.StatusOK); b["status"] != "approved" {
		e.t.Fatalf("budget non approvato: %v", b["status"])
	}
}

// fundEnv è un'organizzazione con il fondo da 1.100.000 € accanto ai 400.000 € della Direzione IT.
type fundEnv struct {
	*budgetEnv
	period, fund, body, cat string
}

func (e *fundEnv) overview(period string) map[string]any {
	e.t.Helper()
	return e.fin.do("GET", "/api/v1/budget/periods/"+period+"/funds", nil, http.StatusOK)
}

func newFundEnv(t *testing.T, prefix string) *fundEnv {
	t.Helper()
	e := &fundEnv{budgetEnv: newBudgetEnv(t, prefix)}
	e.fy = e.fiscalYear("2098", "2098-01-01", "2098-12-31", 0)
	e.period, e.cat = e.periods(e.fy)[0]["id"].(string), e.categories()["CONS"]
	if err := testDB.Owner.QueryRow(t.Context(), `select id::text from governance_bodies where tenant_id = $1 and kind = 'investment_committee'`, e.tenantID).Scan(&e.body); err != nil {
		t.Fatal(err)
	}
	e.fund = e.fin.do("POST", "/api/v1/budget/funds", map[string]any{"name": "Fondo progetti", "owner_id": e.team.member, "body_id": e.body,
		"propose_over_cents": 5_000_000}, http.StatusCreated)["id"].(string)
	e.fin.do("PUT", "/api/v1/budget/periods/"+e.period+"/areas", map[string]any{"envelope_cents": 150_000_000, "assign": true, "areas": []map[string]any{
		{"org_unit_id": e.it, "amount_cents": 40_000_000}, {"fund_id": e.fund, "amount_cents": 110_000_000}}}, http.StatusOK)
	return e
}

// ask scrive il budget della richiesta: now nel 2098, later nel 2099.
func (e *fundEnv) ask(key, action string, now, later int64, want int) map[string]any {
	e.t.Helper()
	line := map[string]any{"cost_category_id": e.cat, "amount_cents": now, "later": []map[string]any{{"offset": 1, "amount_cents": later}}}
	return e.fin.do("PUT", "/api/v1/demand/requests/"+key+"/budget", map[string]any{"fiscal_year_id": e.fy, "action": action, "lines": []map[string]any{line}}, want)
}

func payerOf(sheet map[string]any) map[string]any {
	for _, a := range asList(sheet["areas"]) {
		if asObj(a)["id"] == asObj(sheet["budget"])["allocation_id"] {
			return asObj(a)
		}
	}
	return nil
}

// Dai soldi messi nel fondo a quelli usati dal progetto: chi costa tanto compete per il fondo, chi costa poco lo paga il
// reparto; la proposta della campagna diventa l'importo da firmare; il progetto riceve l'anno a rate e il resto è promesso.
func TestProjectFundFromRaceToInstallments(t *testing.T) {
	e := newFundEnv(t, "fondo")
	big, bigID := e.requestWithUnit("App cliente", e.dsv)
	small, smallID := e.requestWithUnit("Accessibilità del portale", e.dsv)
	camp := "/api/v1/demand/campaigns/" + e.admin.do("POST", "/api/v1/demand/campaigns", map[string]any{"fiscal_year_id": e.fy, "title": "Campagna 2098",
		"phases": campPhases(-9, -1)}, http.StatusCreated)["id"].(string)
	if c := e.admin.do("PATCH", camp, map[string]any{"hold_budgets": true}, http.StatusOK); c["fund_id"] != e.fund || i64(c["envelope_cents"]) != 110_000_000 {
		t.Fatalf("con un fondo solo la gara nasce per quei soldi: %v %v", c["fund_id"], c["envelope_cents"])
	}
	e.admin.do("POST", camp+"/open", nil, http.StatusOK)
	for _, id := range []string{bigID, smallID} {
		e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	}
	e.admin.do("POST", camp+"/candidates", map[string]any{"refs": []string{big, small}}, http.StatusOK)

	// Chi paga si propone sul costo di tutti gli anni; chi è pagato dal reparto non aspetta la gara.
	s := e.ask(big, "save", 20_000_000, 15_000_000, http.StatusOK)
	if p := payerOf(s); p["kind"] != "fund" || asObj(s["waiting"])["fund_id"] != e.fund || i64(asObj(s["budget"])["later_cents"]) != 15_000_000 {
		t.Fatalf("costa più della soglia, lo paga il fondo: %v %v", p, s["waiting"])
	}
	if r := e.ask(big, "send", 20_000_000, 15_000_000, http.StatusUnprocessableEntity); r["code"] != "validation.finance.budget_waits_campaign" {
		t.Fatalf("il fondo aspetta la gara: %v", r)
	}
	e.requesterIsHeld(bigID, big)
	if p := payerOf(e.ask(small, "send", 3_000_000, 0, http.StatusOK)); p["name"] != "Direzione IT" {
		t.Fatalf("costa poco, lo paga il reparto: %v", p)
	}

	row := func(c map[string]any, id string) map[string]any {
		for _, it := range asList(c["items"]) {
			if asObj(it)["id"] == id {
				return asObj(it)
			}
		}
		return nil
	}
	c := e.admin.do("GET", camp+"/census", nil, http.StatusOK)
	if b, sm := row(c, bigID), row(c, smallID); b["inside"] != true || i64(b["asked_cents"]) != 20_000_000 || i64(b["later_cents"]) != 15_000_000 ||
		sm["paid_by"] != "Direzione IT" || sm["ranked"] != false || i64(c["total_cents"]) != 20_000_000 {
		t.Fatalf("in gara solo chi vuole i soldi del fondo: %v / %v", b, sm)
	}
	prop := camp + "/proposals/" + bigID
	give := map[string]any{"amount_cents": 15_000_000, "later_cents": 10_000_000, "note": "Le notifiche personalizzate"}
	e.sponsor.do("PUT", prop, give, http.StatusForbidden)
	e.admin.do("PUT", prop, map[string]any{"amount_cents": 20_000_001}, http.StatusUnprocessableEntity)
	e.admin.do("PUT", camp+"/proposals/"+smallID, map[string]any{"amount_cents": 1}, http.StatusNotFound)
	if b := row(e.admin.do("PUT", prop, map[string]any{"amount_cents": 0}, http.StatusOK), bigID); b["not_now"] != true || b["inside"] != false {
		t.Fatalf("a zero è «non ora»: %v", b)
	}
	if b := row(e.admin.do("PUT", prop, give, http.StatusOK), bigID); i64(b["amount_cents"]) != 15_000_000 || i64(b["asked_cents"]) != 20_000_000 || b["note"] != give["note"] {
		t.Fatalf("la proposta: %v", b)
	}
	e.admin.do("POST", camp+"/close", map[string]any{}, http.StatusOK)
	remembers := func(when string) {
		t.Helper()
		if b := row(e.admin.do("GET", camp+"/census", nil, http.StatusOK), bigID); i64(b["asked_cents"]) != 20_000_000 || i64(b["later_asked_cents"]) != 15_000_000 ||
			i64(b["amount_cents"]) != 15_000_000 || b["note"] != give["note"] {
			t.Fatalf("%s la gara ricorda quanto chiedeva e che cosa resta fuori: %v", when, b)
		}
	}
	remembers("chiusa,")

	// La bozza ha preso l'importo proposto e la firma l'organo del fondo.
	s = e.fin.do("GET", "/api/v1/demand/requests/"+big+"/budget?fiscal_year_id="+e.fy, nil, http.StatusOK)
	budget := asObj(s["budget"])
	if i64(budget["total_cents"]) != 15_000_000 || i64(budget["later_cents"]) != 10_000_000 || budget["status"] != "draft" {
		t.Fatalf("chiusa la gara si firma la proposta: %v", budget)
	}
	if b := asObj(e.sponsor.do("GET", "/api/v1/demand/requests/"+big+"/budget", nil, http.StatusOK)["budget"]); b["payer"] != "Fondo progetti" {
		t.Fatalf("chi firma legge chi paga: %v", b["payer"])
	}
	e.approveBudget(big, budget["id"].(string))
	remembers("firmata,")
	var steps int
	if err := testDB.Owner.QueryRow(t.Context(), `select count(*) from approval_steps s join approval_requests r on r.id = s.request_id join budgets b on b.approval_request_id = r.id
		where b.id = $1 and s.approver_body_id = $2`, budget["id"], e.body).Scan(&steps); err != nil || steps != 1 {
		t.Fatalf("decide l'organo del fondo: %d %v", steps, err)
	}
	e.checkInstallments(bigID)
	e.checkNextYear(bigID)
}

// requesterIsHeld: anche chi scrive il budget senza vedere la finanza aspetta la gara del fondo.
func (e *fundEnv) requesterIsHeld(id, key string) {
	e.t.Helper()
	if _, err := testDB.Owner.Exec(e.t.Context(), `update elements set reporter_id = $2 where id = $1`, id, e.pm.member); err != nil {
		e.t.Fatal(err)
	}
	line := map[string]any{"cost_category_id": e.cat, "amount_cents": 20_000_000, "later": []map[string]any{{"offset": 1, "amount_cents": 15_000_000}}}
	if r := e.pm.do("PUT", "/api/v1/demand/requests/"+key+"/budget", map[string]any{"fiscal_year_id": e.fy, "action": "send", "lines": []map[string]any{line}},
		http.StatusUnprocessableEntity); r["code"] != "validation.finance.budget_waits_campaign" {
		e.t.Fatalf("il fondo aspetta la gara per chiunque: %v", r)
	}
}

// projectOf è il progetto che porta la richiesta.
func (e *fundEnv) projectOf(requestID string) (key string) {
	e.t.Helper()
	if err := testDB.Owner.QueryRow(e.t.Context(), `select project_id::text from project_requests where request_id = $1`, requestID).Scan(&key); err != nil {
		e.t.Fatal(err)
	}
	return key
}

// project è un progetto nato dalla richiesta, che ne porta il budget.
func (e *fundEnv) project(requestID string) string {
	e.t.Helper()
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "App cliente", "template": "mixed"}, http.StatusCreated)
	if _, err := testDB.Owner.Exec(e.t.Context(), `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, e.tenantID, p["id"], requestID); err != nil {
		e.t.Fatal(err)
	}
	return "/api/v1/projects/" + p["key"].(string)
}

func (e *fundEnv) checkInstallments(requestID string) {
	t, prj := e.t, e.project(requestID)
	if m := e.fin.do("GET", prj+"/money", nil, http.StatusOK); m["in_installments"] != false || i64(m["approved_cents"]) != 25_000_000 || i64(m["asked_cents"]) != 35_000_000 ||
		fmt.Sprint(m["payers"]) != "[Fondo progetti]" || m["left_out"] != "Le notifiche personalizzate" || m["decided_by"] == "" {
		t.Fatalf("i soldi del progetto: %v", m)
	}
	e.releasePeriods(e.fy, "release_period_same", "2098-01-01/2098-01-31", "2098-01-01/2098-02-28")
	e.releasePeriods(e.fy, "release_period_order", "2098-01-31/2098-01-01")
	e.releasePeriods(e.fy, "release_period_outside", "2098-12-01/2099-01-31")
	e.releasePeriods(e.fy, "", "2098-09-10/2098-10-05", "2098-01-15/2098-02-20", "2098-05-01/2098-05-01")
	years := asList(e.fin.do("GET", prj+"/money", nil, http.StatusOK)["years"])
	if len(years) != 2 || i64(asObj(years[0])["assigned_cents"]) != 15_000_000 || i64(asObj(years[1])["promised_cents"]) != 10_000_000 {
		t.Fatalf("anno per anno: %v", years)
	}
	if in := asList(asObj(years[0])["installments"]); len(in) != 3 || i64(asObj(in[0])["amount_cents"]) != 5_000_000 || asObj(in[2])["due_on"] != "2098-09-10" || asObj(in[2])["ends_on"] != "2098-10-05" {
		t.Fatalf("le rate nascono uguali, nei periodi della finanza: %v", in)
	}
	if r := e.fin.do("POST", prj+"/tranches", map[string]any{"amount_cents": 100}, http.StatusUnprocessableEntity); r["code"] != "validation.projects.tranche_calendar" {
		t.Fatalf("con i periodi non si sblocca a mano: %v", r)
	}
	year := prj + "/money/" + e.fy
	set := func(u *user, want int, cents ...int64) map[string]any {
		t.Helper()
		var in []map[string]any
		for i, c := range cents {
			in = append(in, map[string]any{"position": i + 1, "amount_cents": c})
		}
		return u.do("PUT", year, map[string]any{"installments": in}, want)
	}
	release := func(u *user, position, want int) map[string]any {
		t.Helper()
		return u.do("POST", year+"/release", map[string]any{"position": position}, want)
	}
	set(e.pm, http.StatusForbidden, 1, 1, 1)
	set(e.team, http.StatusOK, 7_000_000, 5_000_000, 4_000_000)
	if r := release(e.team, 1, http.StatusUnprocessableEntity); r["code"] != "validation.finance.installments_uneven" {
		t.Fatalf("le rate devono fare l'assegnato: %v", r)
	}
	set(e.team, http.StatusOK, 7_000_000, 5_000_000, 3_000_000)
	release(e.team, 2, http.StatusUnprocessableEntity)
	release(e.pm, 1, http.StatusForbidden)
	// Chi segue il fondo legge, prima di sbloccare, che il progetto non è partito; chi non sblocca no.
	if c := asObj(e.team.do("GET", prj+"/money", nil, http.StatusOK)["check"]); c["not_started"] != true {
		t.Fatalf("prima di sbloccare: %v", c)
	}
	if c := e.pm.do("GET", prj+"/money", nil, http.StatusOK)["check"]; c != nil {
		t.Fatalf("chi non sblocca: %v", c)
	}
	m := release(e.team, 1, http.StatusOK) // chi segue il fondo sblocca anche senza seguire la finanza
	if y := asObj(asList(m["years"])[0]); i64(y["released_cents"]) != 7_000_000 || asObj(asList(y["installments"])[0])["released_at"] == nil {
		t.Fatalf("rata sbloccata: %v", y)
	}
	release(e.team, 1, http.StatusUnprocessableEntity)
	set(e.team, http.StatusUnprocessableEntity, 6_000_000, 5_000_000, 4_000_000)
	e.installmentsFollowPeriods(prj)
	if tr := e.fin.do("GET", prj+"/tranches", nil, http.StatusOK); i64(tr["unlocked_cents"]) != 7_000_000 || i64(tr["approved_cents"]) != 25_000_000 || tr["can_unlock"] != false {
		t.Fatalf("le quote delle parti seguono le rate: %v", tr)
	}
}

// releasePeriods scrive i periodi di sblocco di un esercizio, «inizio/fine»; code è l'errore atteso, vuoto se vanno bene.
func (e *fundEnv) releasePeriods(year, code string, ranges ...string) {
	e.t.Helper()
	list, want := []map[string]any{}, http.StatusOK
	for _, r := range ranges {
		start, end, _ := strings.Cut(r, "/")
		list = append(list, map[string]any{"starts_on": start, "ends_on": end})
	}
	if code != "" {
		code, want = "validation.finance."+code, http.StatusUnprocessableEntity
	}
	if r := e.fin.do("PUT", "/api/v1/budget/fiscal-years/"+year+"/release-periods", map[string]any{"periods": list}, want); code != "" && r["code"] != code {
		e.t.Fatalf("periodi %v: %v", ranges, r)
	}
}

// installmentsFollowPeriods: se la finanza cambia i periodi, le rate non ancora date prendono le date nuove; quella data resta com'era.
func (e *fundEnv) installmentsFollowPeriods(prj string) {
	e.t.Helper()
	dates := func() (out []string) {
		y := asObj(asList(e.fin.do("GET", prj+"/money", nil, http.StatusOK)["years"])[0])
		for _, r := range asList(y["installments"]) {
			x := asObj(r)
			out = append(out, fmt.Sprintf("%v/%v %d", x["due_on"], x["ends_on"], i64(x["amount_cents"])))
		}
		return out
	}
	e.releasePeriods(e.fy, "", "2098-03-01/2098-03-31", "2098-06-01/2098-07-15", "2098-09-10/2098-10-05", "2098-11-01/2098-11-30")
	want := []string{"2098-01-15/2098-02-20 7000000", "2098-06-01/2098-07-15 5000000", "2098-09-10/2098-10-05 3000000", "2098-11-01/2098-11-30 0"}
	if got := dates(); !slices.Equal(got, want) {
		e.t.Fatalf("le rate seguono i periodi: %v", got)
	}
	// Un periodo tolto non fa sparire i soldi della sua rata.
	e.releasePeriods(e.fy, "", "2098-03-01/2098-03-31", "2098-06-01/2098-07-15")
	if got := dates(); len(got) != 3 || !strings.HasSuffix(got[2], " 3000000") {
		e.t.Fatalf("rata senza periodo: %v", got)
	}
	e.releasePeriods(e.fy, "", "2098-01-15/2098-02-20", "2098-05-01/2098-05-01", "2098-09-10/2098-10-05")
}

func (e *fundEnv) checkNextYear(requestID string) {
	t := e.t
	nextYear := e.fiscalYear("2099", "2099-01-01", "2099-12-31", 0)
	next := e.periods(nextYear)[0]["id"].(string)
	o := e.overview(next)
	if p := asList(asObj(o["release"])["periods"]); len(p) != 3 || asObj(p[0])["starts_on"] != "2099-01-15" || asObj(p[2])["ends_on"] != "2099-10-05" {
		t.Fatalf("l'esercizio nuovo parte dai periodi di quello prima: %v", o["release"])
	}
	e.releasePeriods(nextYear, "")
	if r := asObj(e.overview(next)["release"]); len(asList(r["periods"])) != 0 || len(asList(r["suggested"])) != 3 {
		t.Fatalf("senza periodi si propongono quelli dell'anno prima: %v", r)
	}
	list := asList(o["promises"])
	if len(list) != 1 || i64(asObj(list[0])["amount_cents"]) != 10_000_000 || asObj(list[0])["element_id"] != requestID {
		t.Fatalf("promessi per l'anno dopo: %v", list)
	}
	f := asObj(asList(o["funds"])[0])
	prev := asObj(f["previous"])
	if i64(f["promised_cents"]) != 10_000_000 || i64(prev["left_cents"]) != 95_000_000 || prev["carry"] != false {
		t.Fatalf("fondo dell'anno dopo: %v", f)
	}
	e.fin.do("PATCH", "/api/v1/budget/allocations/"+prev["node_id"].(string), map[string]any{"end_policy": "carry"}, http.StatusOK)
	confirm := "/api/v1/budget/promises/" + asObj(list[0])["id"].(string) + "/confirm"
	if r := e.fin.do("POST", confirm, nil, http.StatusUnprocessableEntity); r["code"] != "validation.finance.promise_no_money" {
		t.Fatalf("senza soldi nel fondo non si conferma: %v", r)
	}
	e.fin.do("PUT", "/api/v1/budget/periods/"+next+"/areas", map[string]any{"envelope_cents": 90_000_000, "areas": []map[string]any{{"fund_id": e.fund, "amount_cents": 90_000_000}}}, http.StatusOK)
	e.fin.do("POST", confirm, nil, http.StatusNoContent)
	e.fin.do("POST", confirm, nil, http.StatusUnprocessableEntity)
	f = asObj(asList(e.overview(next)["funds"])[0])
	// Nell'anno senza periodi i soldi sono disponibili da subito, anche se l'altro anno li dà a rate.
	money := e.fin.do("GET", "/api/v1/projects/"+e.projectOf(requestID)+"/money", nil, http.StatusOK)
	if y := asObj(asList(money["years"])[1]); i64(y["released_cents"]) != 10_000_000 || len(asList(y["installments"])) != 0 {
		t.Fatalf("anno senza periodi: %v", y)
	}
	if tr := e.fin.do("GET", "/api/v1/projects/"+e.projectOf(requestID)+"/tranches", nil, http.StatusOK); i64(tr["unlocked_cents"]) != 17_000_000 {
		t.Fatalf("sbloccati in tutto: %v", tr)
	}
	if i64(f["promised_cents"]) != 0 || i64(f["given_cents"]) != 10_000_000 || asObj(f["previous"])["carry"] != true {
		t.Fatalf("la promessa è diventata budget: %v", f)
	}
}

// Una promessa tolta avvisa chi aveva scritto il budget e si può rimettere; un fondo con soldi o promesse non si toglie.
func TestFundPromiseRemovedAndFundArchived(t *testing.T) {
	e := newFundEnv(t, "tolto")
	key, id := e.requestWithUnit("App cliente", e.dsv)
	s := e.ask(key, "save", 20_000_000, 15_000_000, http.StatusOK)
	e.approveBudget(key, asObj(s["budget"])["id"].(string))
	next := e.periods(e.fiscalYear("2099", "2099-01-01", "2099-12-31", 0))[0]["id"].(string)
	promise := func() map[string]any { return asObj(asList(e.overview(next)["promises"])[0]) }
	path := "/api/v1/budget/promises/" + promise()["id"].(string)
	if o := asList(e.fin.do("GET", "/api/v1/budget/periods/"+next+"/close-preview", nil, http.StatusOK)["open_decisions"]); len(o) != 1 ||
		asObj(o[0])["kind"] != "promise" || asObj(o[0])["work"] != key+" App cliente" || i64(asObj(o[0])["amount_cents"]) != 15_000_000 {
		t.Fatalf("chiudendo il periodo la promessa resta da confermare: %v", o)
	}
	e.admin.do("POST", path+"/remove", map[string]any{"note": "Si ferma alla prima versione"}, http.StatusNoContent)
	if p := promise(); p["status"] != "removed" || p["note"] != "Si ferma alla prima versione" {
		t.Fatalf("promessa tolta: %v", p)
	}
	if got := e.eventi(e.fin, "promise_removed"); len(got) != 1 || i64(got[0]["amount_cents"]) != 15_000_000 || got[0]["year"] != "2099" {
		t.Fatalf("avviso a chi ha scritto il budget: %v", got)
	}
	if m := e.fin.do("GET", e.project(id)+"/money", nil, http.StatusOK); i64(m["approved_cents"]) != 20_000_000 {
		t.Fatalf("i soldi tolti non contano più: %v", m)
	}
	e.admin.do("POST", path+"/restore", nil, http.StatusNoContent)
	if got := e.eventi(e.fin, "promise_restored"); len(got) != 1 || i64(got[0]["amount_cents"]) != 15_000_000 || got[0]["year"] != "2099" {
		t.Fatalf("chi sapeva dei soldi tolti sa che sono tornati: %v", got)
	}

	kept := func(i int) string { return asObj(asList(e.overview(e.period)["funds"])[i])["kept"].(string) }
	if got := kept(0); got != "Non si può togliere: 150.000 € sono promessi a dei progetti." {
		t.Fatalf("il motivo si sa prima: %q", got)
	}
	fund := "/api/v1/budget/funds/" + e.fund
	e.fin.do("DELETE", fund, nil, http.StatusUnprocessableEntity)
	e.fin.do("PUT", fund, map[string]any{"name": "Fondo innovazione", "owner_id": e.team.member, "body_id": e.body}, http.StatusNoContent)
	if e.allocated(e.period, "Fondo innovazione") != 110_000_000 {
		t.Fatal("il nome nuovo vale anche nella divisione dell'anno")
	}
	empty := map[string]any{"name": " fondo innovazione "}
	e.fin.do("POST", "/api/v1/budget/funds", empty, http.StatusUnprocessableEntity)
	empty["name"] = "Fondo vuoto"
	other := e.fin.do("POST", "/api/v1/budget/funds", empty, http.StatusCreated)["id"].(string)
	if got := kept(1); got != "" {
		t.Fatalf("il fondo vuoto si può togliere: %q", got)
	}
	e.fin.do("DELETE", "/api/v1/budget/funds/"+other, nil, http.StatusNoContent)
	if n := len(asList(e.overview(e.period)["funds"])); n != 1 {
		t.Fatalf("fondi rimasti: %d", n)
	}
	if o := e.dev.do("GET", "/api/v1/budget/periods/"+e.period+"/funds", nil, http.StatusOK); len(asList(o["funds"]))+len(asList(o["promises"])) != 0 || o["can_manage"] != false {
		t.Fatalf("chi non segue il fondo non ne vede i soldi: %v", o)
	}
	if o := e.team.do("GET", "/api/v1/budget/periods/"+e.period+"/funds", nil, http.StatusOK); len(asList(o["funds"])) != 1 {
		t.Fatalf("chi segue il fondo lo vede: %v", o)
	}
}

// Quando arriva il periodo di sblocco, la rata da dare è tra le cose da fare di chi segue il fondo.
func TestInstallmentDueInTodo(t *testing.T) {
	e := newFundEnv(t, "scade")
	year := time.Now().UTC().Year()
	e.fy = e.fiscalYear(fmt.Sprint(year), fmt.Sprintf("%d-01-01", year), fmt.Sprintf("%d-12-31", year), 0)
	period := e.periods(e.fy)[0]["id"].(string)
	e.fin.do("PUT", "/api/v1/budget/periods/"+period+"/areas", map[string]any{"envelope_cents": 50_000_000, "areas": []map[string]any{{"fund_id": e.fund, "amount_cents": 50_000_000}}}, http.StatusOK)
	key, id := e.request("App cliente")
	e.approveBudget(key, asObj(e.ask(key, "save", 20_000_000, 0, http.StatusOK)["budget"])["id"].(string))
	prj := e.project(id)
	due := func(u *user) (n int) {
		for _, it := range asList(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["requests"]) {
			if asObj(it)["kind"] == "installment_due" {
				n++
			}
		}
		return n
	}
	if due(e.team) != 0 {
		t.Fatal("senza periodi di sblocco non c'è niente da sbloccare")
	}
	e.releasePeriods(e.fy, "", fmt.Sprintf("%d-01-01/%d-12-31", year, year))
	if due(e.team) != 1 || due(e.fin) != 0 || due(e.pm) != 0 {
		t.Fatalf("la rata scaduta è di chi segue il fondo: %d %d %d", due(e.team), due(e.fin), due(e.pm))
	}
	e.team.do("POST", prj+"/money/"+e.fy+"/release", map[string]any{"position": 1}, http.StatusOK)
	if due(e.team) != 0 {
		t.Fatal("sbloccata la rata, la voce se ne va")
	}
}
