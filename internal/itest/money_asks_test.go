//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand"
)

// moneyEnv è un progetto in corso che porta la richiesta e il suo budget di 90.000 €, pagato da Sviluppo (150.000 €), con la
// baseline fissata. Lo sponsor della richiesta decide per il business; pm guida il progetto; cura guida la domanda.
type moneyEnv struct {
	*budgetEnv
	period, area           string
	req, reqID, prj, prjID string
	budget                 string
}

func newMoneyEnv(t *testing.T, prefix string) *moneyEnv {
	t.Helper()
	e := &moneyEnv{budgetEnv: newBudgetEnv(t, prefix)}
	period, ids := e.baseTree()
	e.period, e.area = period, ids["dev"]
	e.req, e.reqID, e.prj, e.prjID, _ = e.returnPair("Portale clienti", period, ids["dev"])
	e.sql(`update project_requests set carries_request_scope = true where project_id = $1`, e.prjID)
	e.sql(`update ext_demand set estimate_high_cents = 9000000 where element_id = $1`, e.reqID)
	e.role(e.prjID, "project_manager", e.pm.member)
	e.role(e.reqID, "demand_manager", e.team.member)
	e.budget = e.newBudget(e.reqID, e.categories()["CONS"], 9_000_000, map[string]any{"allocation_id": ids["dev"]})["id"].(string)
	e.approveBudget(e.req, e.budget)
	// Lo stanziamento di prova del progetto non serve: i soldi sono sulla richiesta.
	e.pm.do("POST", "/api/v1/projects/"+e.prj+"/items", map[string]any{"kind": "milestone", "title": "Avvio del servizio", "date": "2026-11-30"}, http.StatusCreated)
	e.pm.do("POST", "/api/v1/projects/"+e.prj+"/baselines", map[string]any{"note": "Piano approvato"}, http.StatusCreated)
	return e
}

func (e *budgetEnv) sql(q string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Owner.Exec(e.t.Context(), q, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *budgetEnv) role(el, key, member string) {
	e.t.Helper()
	e.asTx("", false, func(tx pgx.Tx) {
		if err := engine.SetStakeholder(e.t.Context(), tx, engine.Actor{Permissions: []string{"*"}}, el, key, member, "", false); err != nil {
			e.t.Fatal(err)
		}
	})
}

// decides riporta il progetto al business e decide per lui.
func (e *moneyEnv) decides(body map[string]any, status int) map[string]any {
	e.t.Helper()
	e.pm.do("POST", "/api/v1/projects/"+e.prj+"/return", map[string]any{"reason": "Con questi soldi non ci stiamo"}, http.StatusCreated)
	return e.sponsor.do("POST", "/api/v1/portal/requests/"+e.req+"/return/decide", body, status)
}

func (e *moneyEnv) asks(u *user, ref string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, it := range asList(u.do("GET", "/api/v1/elements/"+ref+"/budget-asks", nil, http.StatusOK)["items"]) {
		out = append(out, asObj(it))
	}
	return out
}

// ask è la domanda più recente: se non c'è la prova si ferma.
func (e *moneyEnv) ask(u *user, ref string) map[string]any {
	e.t.Helper()
	all := e.asks(u, ref)
	if len(all) == 0 {
		e.t.Fatal("nessuna domanda di soldi")
	}
	return all[0]
}

// signsBudget decide il budget in attesa, un passo alla volta, come amministratore.
func (e *moneyEnv) signsBudget(decision, comment string) {
	e.t.Helper()
	for range 6 {
		step := e.budgetStep()
		if step == "" {
			return
		}
		e.admin.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": decision, "comment": comment}, http.StatusNoContent)
	}
}

// budgetStep è il passo del budget che aspetta una decisione; vuoto se non ce n'è.
func (e *moneyEnv) budgetStep() string {
	e.t.Helper()
	for _, a := range asList(e.admin.do("GET", "/api/v1/elements/"+e.req, nil, http.StatusOK)["approvals"]) {
		if asObj(a)["subject"] != "budget" || asObj(a)["status"] != "pending" {
			continue
		}
		for _, st := range asList(asObj(a)["steps"]) {
			if asObj(st)["decision"] == "pending" {
				return asObj(st)["id"].(string)
			}
		}
	}
	return ""
}

// approved è quanto ha adesso il progetto.
func (e *moneyEnv) approved() int64 {
	e.t.Helper()
	n := asObj(e.pm.do("GET", "/api/v1/projects/"+e.prj+"/overview", nil, http.StatusOK)["numbers"])
	return i64(asObj(n["budget"])["approved_cents"])
}

func (e *moneyEnv) changes() []map[string]any {
	e.t.Helper()
	out := []map[string]any{}
	for _, it := range asList(e.pm.do("GET", "/api/v1/projects/"+e.prj+"/change-requests", nil, http.StatusOK)["items"]) {
		out = append(out, asObj(it))
	}
	return out
}

func (e *moneyEnv) baseline() map[string]any {
	e.t.Helper()
	return asObj(asList(e.pm.do("GET", "/api/v1/projects/"+e.prj+"/baselines", nil, http.StatusOK)["items"])[0])
}

func (e *moneyEnv) hears(who string, u *user, event string, cents int64, note string) {
	e.t.Helper()
	got := e.eventi(u, event)
	if len(got) != 1 || i64(got[0]["amount_cents"]) != cents || (note != "" && got[0]["note"] != note) {
		e.t.Fatalf("%s deve leggere %s di %d (%s): %v", who, event, cents, note, got)
	}
}

func (e *budgetEnv) todos(u *user, kind string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	all := u.do("GET", "/api/v1/todo", nil, http.StatusOK)
	for _, section := range []string{"requests", "projects"} {
		for _, it := range asList(all[section]) {
			if asObj(it)["kind"] == kind {
				out = append(out, asObj(it))
			}
		}
	}
	return out
}

const moreMoney = 2_000_000

func moreBudget() map[string]any {
	return map[string]any{"decision": "variation", "extra_budget_cents": moreMoney, "note": "Serve il collaudo con i clienti"}
}

// Il business chiede 20.000 € in più: nasce una nuova versione del budget che va alla firma, la richiesta prosegue, il progetto
// lavora con i soldi di prima e, firmata, ha i soldi nuovi senza altre firme.
func TestBusinessAskForMoneyReachesTheProject(t *testing.T) {
	e := newMoneyEnv(t, "msi")
	e.decides(moreBudget(), http.StatusOK)
	if got := e.statusOf(e.req); got != "In esecuzione" {
		t.Fatalf("la richiesta prosegue da dove era partita: %q", got)
	}
	if got := e.approved(); got != 9_000_000 {
		t.Fatalf("fino alla firma restano i soldi di prima: %d", got)
	}
	for who, u := range map[string]*user{"il business": e.sponsor, "chi guida il progetto": e.pm} {
		ref := e.req
		if u == e.pm {
			ref = e.prj
		}
		a := e.asks(u, ref)
		if len(a) != 1 || a[0]["status"] != "submitted" || i64(a[0]["delta_cents"]) != moreMoney || len(asList(a[0]["waiting_on"])) == 0 || a[0]["asked_by"] != "sponsor" {
			t.Fatalf("%s legge quanto si aspetta e chi firma: %v", who, a)
		}
	}
	signer := e.admin.do("GET", "/api/v1/approvals/steps/"+e.budgetStep()+"/budget-ask", nil, http.StatusOK)
	if k := asObj(signer["ask"]); k["origin"] != "business" || k["reason"] != "Serve il collaudo con i clienti" || i64(k["delta_cents"]) != moreMoney {
		t.Fatalf("chi firma legge perché: %v", signer)
	}
	// Chi ha chiesto i soldi non se li firma.
	if r := e.sponsor.doRaw("POST", "/api/v1/approvals/steps/"+e.budgetStep()+"/decision", map[string]any{"decision": "approved"}); r.status < 400 {
		t.Fatalf("chi chiede non firma: %d %s", r.status, r.body)
	}
	e.signsBudget("approved", "Va bene")
	if got := e.approved(); got != 9_000_000+moreMoney {
		t.Fatalf("firmati, i soldi ci sono: %d", got)
	}
	e.hears("chi guida il progetto", e.pm, "money_granted", moreMoney, "")
	e.hears("il business", e.sponsor, "money_granted", moreMoney, "")
	e.hears("chi cura la richiesta", e.team, "money_granted", moreMoney, "")
	if a := e.ask(e.sponsor, e.req); a["status"] != "approved" || i64(a["granted_cents"]) != moreMoney {
		t.Fatalf("il portale dice com'è finita: %v", a)
	}
	if cr := e.changes(); len(cr) != 0 {
		t.Fatalf("un aumento già firmato non si rifirma: %v", cr)
	}
	if b := e.baseline(); b["from_budget"] != true || i64(asObj(b["budget"])["approved_cents"]) != 9_000_000+moreMoney {
		t.Fatalf("la baseline prende il budget nuovo: %v", b)
	}
	// La stima della richiesta resta quella con cui è stata valutata.
	var high int64
	if err := e.d.Owner.QueryRow(t.Context(), `select estimate_high_cents from ext_demand where element_id = $1`, e.reqID).Scan(&high); err != nil || high != 9_000_000 {
		t.Fatalf("stima: %d %v", high, err)
	}
}

// Chi firma dice di no: restano i soldi di prima, tutti lo sanno con il motivo e si può chiedere di nuovo.
func TestBusinessAskForMoneyRefused(t *testing.T) {
	e := newMoneyEnv(t, "mno")
	e.decides(moreBudget(), http.StatusOK)
	e.signsBudget("rejected", "Quest'anno non ce la facciamo")
	if got := e.approved(); got != 9_000_000 {
		t.Fatalf("restano i soldi di prima: %d", got)
	}
	for who, u := range map[string]*user{"chi guida il progetto": e.pm, "il business": e.sponsor, "chi cura la richiesta": e.team} {
		e.hears(who, u, "money_refused", moreMoney, "Quest'anno non ce la facciamo")
	}
	if a := e.ask(e.sponsor, e.req); a["status"] != "rejected" || a["decision_note"] != "Quest'anno non ce la facciamo" {
		t.Fatalf("il portale dice il motivo: %v", a)
	}
	// Una seconda domanda non inciampa nella versione respinta.
	e.decides(moreBudget(), http.StatusOK)
	if a := e.asks(e.sponsor, e.req); len(a) != 2 || a[0]["status"] != "submitted" {
		t.Fatalf("la seconda domanda va alla firma: %v", a)
	}
}

// Se la versione non può partire la decisione del business non si perde: la trova chi gestisce i budget, con il motivo.
func TestMoneyAskThatCannotLeaveWaitsForFinance(t *testing.T) {
	e := newMoneyEnv(t, "mfe")
	body := moreBudget()
	body["extra_budget_cents"] = 7_000_000 // Sviluppo ha 150.000 €: 30.000 sono già del progetto e 90.000 della richiesta
	e.decides(body, http.StatusOK)
	if got := e.statusOf(e.req); got != "In esecuzione" {
		t.Fatalf("la richiesta prosegue: %q", got)
	}
	a := e.asks(e.sponsor, e.req)
	if len(a) != 1 || a[0]["status"] != "to_send" || asObj(a[0]["blocked"])["code"] != "validation.finance.budget_exceeds_allocation" || a[0]["can_answer"] != false {
		t.Fatalf("il portale dice la verità: %v", a)
	}
	mine := e.todos(e.fin, "money_ask")
	if len(mine) != 1 || i64(mine[0]["amount_cents"]) != 7_000_000 || asObj(mine[0]["blocked"])["code"] == nil || mine[0]["note"] != body["note"] {
		t.Fatalf("chi gestisce i budget la trova in «Da fare»: %v", mine)
	}
	e.hears("chi gestisce i budget", e.fin, "money_asked", 7_000_000, "")
	url := "/api/v1/finance/budget-asks/" + mine[0]["id"].(string)
	e.pm.do("POST", url+"/send", nil, http.StatusForbidden)
	if r := e.fin.do("POST", url+"/send", nil, http.StatusOK); r["status"] != "to_send" || r["blocked"] == nil {
		t.Fatalf("i soldi mancano ancora: %v", r)
	}
	e.fin.do("PUT", "/api/v1/budget/allocations/"+e.area+"/amount", map[string]any{"amount_cents": 25_000_000}, http.StatusOK)
	if r := e.fin.do("POST", url+"/send", nil, http.StatusOK); r["status"] != "submitted" {
		t.Fatalf("trovati i soldi, va alla firma: %v", r)
	}
	e.fin.do("POST", url+"/send", nil, http.StatusUnprocessableEntity)
	if left := e.todos(e.fin, "money_ask"); len(left) != 0 {
		t.Fatalf("inviata, non è più da fare: %v", left)
	}
	e.signsBudget("approved", "Va bene")
	if got := e.approved(); got != 16_000_000 {
		t.Fatalf("i soldi ci sono: %d", got)
	}

	// Chi gestisce i budget può anche dire di no senza mandarla alla firma.
	body["extra_budget_cents"] = 20_000_000
	e.decides(body, http.StatusOK)
	url = "/api/v1/finance/budget-asks/" + e.todos(e.fin, "money_ask")[0]["id"].(string)
	e.fin.do("POST", url+"/close", map[string]any{"note": " "}, http.StatusUnprocessableEntity)
	if r := e.fin.do("POST", url+"/close", map[string]any{"note": "L'area non ha altri soldi"}, http.StatusOK); r["status"] != "rejected" {
		t.Fatalf("chiusa: %v", r)
	}
	e.hears("il business", e.sponsor, "money_refused", 20_000_000, "L'area non ha altri soldi")
}

// Una versione già in corso non si sovrascrive: la domanda aspetta, e la versione scritta a mano che la copre la chiude.
func TestMoneyAskIsFilledByHandWrittenVersion(t *testing.T) {
	e := newMoneyEnv(t, "mma")
	hand := e.newBudget(e.reqID, e.categories()["CONS"], 12_000_000, map[string]any{"kind": "revised", "allocation_id": e.area})["id"].(string)
	e.decides(moreBudget(), http.StatusOK)
	if a := e.ask(e.sponsor, e.req); a["status"] != "to_send" {
		t.Fatalf("c'è già una versione in corso: %v", a)
	}
	e.fin.do("POST", "/api/v1/finance/budgets/"+hand+"/submit", nil, http.StatusOK)
	if a := e.ask(e.sponsor, e.req); a["status"] != "submitted" {
		t.Fatalf("la versione inviata copre la domanda: %v", a)
	}
	// Ritirata dalla firma, la domanda torna da inviare con il motivo.
	for _, a := range asList(e.admin.do("GET", "/api/v1/elements/"+e.req, nil, http.StatusOK)["approvals"]) {
		if asObj(a)["subject"] == "budget" && asObj(a)["status"] == "pending" {
			e.fin.do("POST", "/api/v1/approvals/requests/"+asObj(a)["id"].(string)+"/withdraw", map[string]any{"reason": "Manca un preventivo"}, http.StatusNoContent)
		}
	}
	if a := e.ask(e.sponsor, e.req); a["status"] != "to_send" || asObj(a["blocked"])["code"] != "validation.finance.ask_withdrawn" {
		t.Fatalf("la domanda non si perde: %v", a)
	}
	e.fin.do("POST", "/api/v1/finance/budgets/"+hand+"/submit", nil, http.StatusOK)
	e.signsBudget("approved", "Va bene")
	if a := e.ask(e.sponsor, e.req); a["status"] != "approved" || i64(a["granted_cents"]) != 3_000_000 || e.approved() != 12_000_000 {
		t.Fatalf("approvata con il suo importo: %v", a)
	}
}

// Solo giorni: la richiesta prosegue e chi guida il progetto sa che deve aggiornare il piano.
func TestBusinessGivesMoreDays(t *testing.T) {
	e := newMoneyEnv(t, "mgi")
	e.decides(map[string]any{"decision": "variation", "extra_days": 20, "note": "Dopo la chiusura di bilancio"}, http.StatusOK)
	if got := e.statusOf(e.req); got != "In esecuzione" {
		t.Fatalf("la richiesta prosegue: %q", got)
	}
	if got := e.eventi(e.pm, "days_granted"); len(got) != 1 || i64(got[0]["days"]) != 20 {
		t.Fatalf("chi guida il progetto lo sa: %v", got)
	}
	if td := e.todos(e.pm, "plan_days"); len(td) != 1 || i64(td[0]["days"]) != 20 || td[0]["key"] != e.prj {
		t.Fatalf("e lo trova in «Da fare»: %v", td)
	}
	if len(e.asks(e.sponsor, e.req)) != 0 {
		t.Fatal("senza soldi non nasce nessuna domanda")
	}
	e.sponsor.do("POST", "/api/v1/projects/"+e.prj+"/return/plan-updated", nil, http.StatusForbidden)
	if st := e.pm.do("POST", "/api/v1/projects/"+e.prj+"/return/plan-updated", nil, http.StatusOK); len(asList(st["plan_days"])) != 0 {
		t.Fatalf("piano aggiornato: %v", st["plan_days"])
	}
	if td := e.todos(e.pm, "plan_days"); len(td) != 0 {
		t.Fatalf("fatto, la voce sparisce: %v", td)
	}
}

func (e *moneyEnv) change(cents int64, end string, status int) map[string]any {
	e.t.Helper()
	body := map[string]any{"title": "Collaudo più lungo", "reason": "Il collaudo chiede un mese in più", "proposed_budget_cents": cents}
	if end != "" {
		body["proposed_end"] = end
	}
	return e.pm.do("POST", "/api/v1/projects/"+e.prj+"/change-requests", body, status)
}

// Una variazione con un importo nuovo si firma una volta sola: chi firma i soldi approva anche la variazione.
func TestChangeWithMoneyHasOneSignature(t *testing.T) {
	e := newMoneyEnv(t, "mcr")
	cr := e.change(11_500_000, "2026-12-20", http.StatusCreated)
	if cr["status"] != "pending" || cr["blocked"] != nil || i64(cr["current_budget_cents"]) != 9_000_000 {
		t.Fatalf("la variazione aspetta la firma del budget: %v", cr)
	}
	for _, a := range asList(e.admin.do("GET", "/api/v1/elements/"+e.prj, nil, http.StatusOK)["approvals"]) {
		if asObj(a)["subject"] == "change_request" {
			t.Fatalf("non c'è una seconda firma: %v", a)
		}
	}
	signer := e.admin.do("GET", "/api/v1/approvals/steps/"+e.budgetStep()+"/budget-ask", nil, http.StatusOK)
	if c := asObj(signer["change"]); c["proposed_end"] != "2026-12-20" || c["reason"] != "Il collaudo chiede un mese in più" || i64(asObj(signer["ask"])["delta_cents"]) != 2_500_000 {
		t.Fatalf("chi firma legge motivo e scadenza: %v", signer)
	}
	e.signsBudget("approved", "Va bene")
	if got := e.approved(); got != 11_500_000 {
		t.Fatalf("il budget sale: %d", got)
	}
	got := e.changes()
	if len(got) != 1 || got[0]["status"] != "approved" || got[0]["new_baseline"] == nil {
		t.Fatalf("con la stessa firma è approvata la variazione, e non ne nascono altre: %v", got)
	}
	if b := e.baseline(); i64(asObj(b["budget"])["approved_cents"]) != 11_500_000 || b["from_budget"] != false {
		t.Fatalf("una sola baseline nuova, con i soldi nuovi: %v", b)
	}
	plan := e.pm.do("GET", "/api/v1/projects/"+e.prj+"/plan", nil, http.StatusOK)
	if p := asObj(plan["project"]); p["target"] != "2026-12-20" {
		t.Fatalf("scadenza nuova: %v", p)
	}
}

// Respinta non cambia niente; ritirare la variazione ritira il budget e ritirare il budget rimette la variazione da inviare.
func TestChangeWithMoneyIsRefusedOrWithdrawn(t *testing.T) {
	e := newMoneyEnv(t, "mcw")
	before := e.baseline()["id"]
	nothing := func(what, status string) {
		t.Helper()
		if c := e.changes()[0]; c["status"] != status || e.approved() != 9_000_000 || e.baseline()["id"] != before || e.budgetStep() != "" {
			t.Fatalf("%s: %v, %d €, passo %q", what, c["status"], e.approved()/100, e.budgetStep())
		}
		var open int
		if err := e.d.Owner.QueryRow(t.Context(), `select count(*) from budgets where element_id = $1 and status = 'submitted'`, e.reqID).Scan(&open); err != nil || open != 0 {
			t.Fatalf("%s: restano %d versioni alla firma %v", what, open, err)
		}
	}
	e.change(11_500_000, "2026-12-20", http.StatusCreated)
	e.signsBudget("rejected", "Troppo")
	nothing("respinta", "rejected")

	cr := e.change(11_000_000, "", http.StatusCreated)
	if cr["status"] != "pending" {
		t.Fatalf("dopo un no si può chiedere di nuovo: %v", cr)
	}
	e.pm.do("POST", "/api/v1/change-requests/"+cr["id"].(string)+"/withdraw", nil, http.StatusOK)
	nothing("ritirata", "withdrawn")
	var drafts int
	if err := e.d.Owner.QueryRow(t.Context(), `select count(*) from budgets where element_id = $1 and status = 'draft'`, e.reqID).Scan(&drafts); err != nil || drafts != 0 {
		t.Fatalf("non resta una bozza: %d %v", drafts, err)
	}

	cr = e.change(11_000_000, "", http.StatusCreated)
	e.admin.do("POST", "/api/v1/approvals/requests/"+cr["approval_request_id"].(string)+"/withdraw", map[string]any{"reason": "Da rivedere"}, http.StatusNoContent)
	nothing("budget ritirato", "draft")
	if b := asObj(e.changes()[0]["blocked"]); b["code"] != "validation.finance.ask_withdrawn" {
		t.Fatalf("la variazione dice perché è tornata: %v", b)
	}
	if got := e.pm.do("POST", "/api/v1/change-requests/"+cr["id"].(string)+"/submit", map[string]any{}, http.StatusOK); got["status"] != "pending" {
		t.Fatalf("inviata di nuovo: %v", got)
	}
	e.signsBudget("approved", "Va bene")
	if got := e.approved(); got != 11_000_000 {
		t.Fatalf("approvata: %d", got)
	}
}

// Senza abbastanza soldi la variazione resta da inviare con il perché, e inviarla a mano lo dice subito.
func TestChangeWithMoneyThatCannotLeave(t *testing.T) {
	e := newMoneyEnv(t, "mcb")
	cr := e.change(20_000_000, "", http.StatusCreated)
	if cr["status"] != "draft" || asObj(cr["blocked"])["code"] != "validation.finance.budget_exceeds_allocation" {
		t.Fatalf("resta da inviare con il motivo: %v", cr)
	}
	if c := errorCode(e.pm.doRaw("POST", "/api/v1/change-requests/"+cr["id"].(string)+"/submit", map[string]any{})); c != "validation.finance.budget_exceeds_allocation" {
		t.Fatalf("inviarla dice perché: %q", c)
	}
	// Annullato il progetto, non resta niente in sospeso.
	e.moveTo(e.prjID, "Annullato")
	if c := e.changes()[0]; c["status"] != "withdrawn" {
		t.Fatalf("la variazione si ritira con il progetto: %v", c["status"])
	}
	if left := e.todos(e.fin, "money_ask"); len(left) != 0 {
		t.Fatalf("e chi gestisce i budget non la trova più: %v", left)
	}
}

// L'importo di un progetto su più anni è quello di tutti gli anni: la differenza si aggiunge all'anno in corso.
func TestChangeWithMoneyOverMoreYears(t *testing.T) {
	e := newFundEnv(t, "mpl")
	key, id := e.requestWithUnit("App cliente", e.dsv)
	budget := asObj(e.ask(key, "save", 20_000_000, 10_000_000, http.StatusOK)["budget"])["id"].(string)
	e.approveBudget(key, budget)
	prj := e.project(id)
	prjID := e.projectOf(id)
	e.sql(`update project_requests set carries_request_scope = true where project_id = $1`, prjID)
	e.admin.do("POST", prj+"/items", map[string]any{"kind": "milestone", "title": "Avvio", "date": "2098-11-30"}, http.StatusCreated)
	e.admin.do("POST", prj+"/baselines", map[string]any{"note": "Piano"}, http.StatusCreated)
	cr := e.admin.do("POST", prj+"/change-requests", map[string]any{"reason": "Un modulo in più", "proposed_budget_cents": 32_000_000}, http.StatusCreated)
	if i64(cr["current_budget_cents"]) != 30_000_000 {
		t.Fatalf("in vigore ci sono tutti gli anni: %v", cr)
	}
	var now, later int64
	if err := e.d.Owner.QueryRow(t.Context(), `select (select sum(amount_cents) from budget_lines where budget_id = b.id),
		(select sum(y.amount_cents) from budget_lines l join budget_line_years y on y.line_id = l.id where l.budget_id = b.id)
		from budgets b where b.element_id = $1 and b.kind = 'revised'`, id).Scan(&now, &later); err != nil || now != 22_000_000 || later != 10_000_000 {
		t.Fatalf("la nuova versione: %d adesso e %d dopo (%v)", now, later, err)
	}
}

// Un aumento già approvato non si rifirma; una previsione oltre la tolleranza sì, e la può firmare anche chi l'ha provocata.
func TestApprovedIncreaseIsNotSignedTwice(t *testing.T) {
	e := newMoneyEnv(t, "mnb")
	e.role(e.prjID, "sponsor", e.fin.member)
	up := e.newBudget(e.reqID, e.categories()["CONS"], 11_500_000, map[string]any{"kind": "revised", "allocation_id": e.area})["id"].(string)
	e.approveBudget(e.req, up)
	if cr := e.changes(); len(cr) != 0 {
		t.Fatalf("il budget firmato non apre una variazione: %v", cr)
	}
	if b := e.baseline(); b["from_budget"] != true || i64(asObj(b["budget"])["approved_cents"]) != 11_500_000 {
		t.Fatalf("la baseline prende il budget nuovo: %v", b)
	}
	if n := e.auditConteggio("plan.baseline.budget"); n != 1 {
		t.Fatalf("con la sua traccia nel registro: %d", n)
	}
	// La previsione la pubblica fin, che è anche l'unico firmatario delle variazioni.
	fc := e.newBudget(e.reqID, e.categories()["CONS"], 13_000_000, map[string]any{"kind": "forecast"})["id"].(string)
	e.fin.do("POST", "/api/v1/finance/budgets/"+fc+"/submit", nil, http.StatusOK)
	cr := e.changes()
	if len(cr) != 1 || cr[0]["origin"] != "tolerance" || cr[0]["status"] != "pending" {
		t.Fatalf("la previsione oltre la tolleranza va alla firma: %v", cr)
	}
	e.decideInbox(e.fin, "Change request: "+cr[0]["key"].(string), "approved")
	if got := e.changes()[0]["status"]; got != "approved" {
		t.Fatalf("firmata da chi l'ha provocata, perché l'ha aperta Regia: %v", got)
	}
}

// Annullare il progetto da solo lascia i soldi sulla richiesta: la conferma lo dice, chi la cura lo trova in «Da fare» e si
// possono ancora liberare dopo.
func TestCancelledProjectSaysWhereTheMoneyStays(t *testing.T) {
	e := newMoneyEnv(t, "man")
	e.says("annullare", e.stepNotices(e.prjID, "Annullato"), "90.000 € restano fermi sulla richiesta "+e.req)
	e.moveTo(e.prjID, "Annullato")
	if got := e.statusOf(e.req); got != "In esecuzione" {
		t.Fatalf("la richiesta non si sposta da sola: %q", got)
	}
	held := e.todos(e.team, "money_held")
	if len(held) != 1 || held[0]["key"] != e.req || held[0]["context_key"] != e.prj || i64(held[0]["amount_cents"]) != 9_000_000 {
		t.Fatalf("chi cura la richiesta la trova in «Da fare»: %v", held)
	}
	if other := e.todos(e.dev, "money_held"); len(other) != 0 {
		t.Fatalf("gli altri no: %v", other)
	}
	st := e.fin.do("GET", "/api/v1/projects/"+e.prj+"/return", nil, http.StatusOK)
	if st["money_held"] != true || st["can_close"] != true {
		t.Fatalf("la scheda offre di liberarli: %v", st)
	}
	e.fin.do("POST", "/api/v1/projects/"+e.prj+"/close-return", map[string]any{"reason": "Non si fa più"}, http.StatusOK)
	if n := e.nodeOf(e.period, "Sviluppo"); i64(n["approved_cents"]) != 0 {
		t.Fatalf("i soldi sono liberi: %v", n)
	}
	if got := e.statusOf(e.req); got != "Respinta" {
		t.Fatalf("la richiesta si chiude: %q", got)
	}
	if held := e.todos(e.team, "money_held"); len(held) != 0 {
		t.Fatalf("la voce sparisce: %v", held)
	}
	if c := errorCode(e.fin.doRaw("POST", "/api/v1/projects/"+e.prj+"/close-return", map[string]any{"reason": "ancora"})); c != "validation.sendback.project_closed" {
		t.Fatalf("non resta niente da liberare: %q", c)
	}
}

// Chiudere un progetto lo decide il business: chi lo guida lo propone. L'organizzazione può scegliere altro.
func TestBusinessDecidesTheClosing(t *testing.T) {
	e := newMoneyEnv(t, "mch")
	url := "/api/v1/projects/" + e.prj
	mode := func(u *user) string {
		t.Helper()
		c := asObj(u.do("GET", url+"/return", nil, http.StatusOK)["close"])
		return fmt.Sprint(c["mode"], " ", c["why"])
	}
	if got := mode(e.pm); got != "propose business" {
		t.Fatalf("chi guida il progetto propone: %q", got)
	}
	if got := mode(e.fin) + ", " + mode(e.admin); got != "direct finance, direct decider" {
		t.Fatalf("la finanza chiude, e anche chi ha aperto la richiesta: %q", got)
	}
	if c := errorCode(e.pm.doRaw("POST", url+"/close-return", map[string]any{"reason": "Non serve più"})); c != "validation.sendback.business_closes" {
		t.Fatalf("chi guida il progetto non chiude da solo: %q", c)
	}
	ret := e.pm.do("POST", url+"/return", map[string]any{"reason": "Non serve più", "close": true}, http.StatusCreated)
	if ret["outcome"] != "close_proposed" || ret["status"] != "open" || e.statusOf(e.prj) == "Annullato" {
		t.Fatalf("proposta: %v", ret)
	}
	if got := e.eventi(e.sponsor, "close_proposed"); len(got) != 1 {
		t.Fatalf("il business lo sa: %v", got)
	}
	e.sponsor.do("POST", "/api/v1/portal/requests/"+e.req+"/return/decide", map[string]any{"decision": "proceed", "note": "Andiamo avanti"}, http.StatusOK)
	if got := e.statusOf(e.req); got != "In esecuzione" {
		t.Fatalf("si continua: %q", got)
	}
	e.pm.do("POST", url+"/return", map[string]any{"reason": "Il fornitore è fallito", "close": true}, http.StatusCreated)
	e.sponsor.do("POST", "/api/v1/portal/requests/"+e.req+"/return/decide", map[string]any{"decision": "close", "note": "D'accordo"}, http.StatusOK)
	if got := e.statusOf(e.prj); got != "Annullato" {
		t.Fatalf("il business ha confermato: %q", got)
	}
	// Chi gestisce i budget sa che i soldi sono tornati: 90.000 € della richiesta e 30.000 € messi da parte per il progetto.
	e.hears("chi gestisce i budget", e.fin, "budget_freed", 12_000_000, "")
}

func TestOrganizationLetsTheProjectLeadClose(t *testing.T) {
	e := newMoneyEnv(t, "mcs")
	if st := e.admin.do("PUT", "/api/v1/demand/settings", map[string]any{"return_phase": "Triage"}, http.StatusOK); st["business_closes"] != true {
		t.Fatalf("di partenza decide il business: %v", st)
	}
	if st := e.admin.do("PUT", "/api/v1/demand/settings", map[string]any{"business_closes": false}, http.StatusOK); st["business_closes"] != false || st["return_phase"] != "Triage" {
		t.Fatalf("la scelta non tocca il resto: %v", st)
	}
	e.pm.do("PUT", "/api/v1/demand/settings", map[string]any{"business_closes": true}, http.StatusForbidden)
	e.pm.do("POST", "/api/v1/projects/"+e.prj+"/close-return", map[string]any{"reason": "Non serve più"}, http.StatusOK)
	if got := e.statusOf(e.prj); got != "Annullato" {
		t.Fatalf("chiude chi guida il progetto: %q", got)
	}
}

// Senza nessuno che parli per il business non c'è a chi proporre: si chiude direttamente, e la pagina dice perché.
func TestClosingWithoutABusinessVoice(t *testing.T) {
	e := newMoneyEnv(t, "mcn")
	e.sql(`update elements set reporter_id = null where id = $1`, e.reqID)
	e.sql(`delete from role_assignments where element_id = $1`, e.reqID)
	if c := asObj(e.pm.do("GET", "/api/v1/projects/"+e.prj+"/return", nil, http.StatusOK)["close"]); c["mode"] != "direct" || c["why"] != "nobody" {
		t.Fatalf("nessuno decide per il business: %v", c)
	}
}

// Un budget respinto o rinviato lo sa anche chi aspetta i soldi, con il motivo.
func TestReturnedBudgetTellsWhoWaits(t *testing.T) {
	e := newMoneyEnv(t, "mre")
	for _, c := range []struct{ decision, event string }{{"deferred", "budget_deferred"}, {"rejected", "budget_rejected"}} {
		id := ""
		for _, it := range asList(e.fin.do("GET", "/api/v1/finance/budgets?element="+e.req+"&all=true", nil, http.StatusOK)["items"]) {
			if asObj(it)["status"] == "draft" {
				id = asObj(it)["id"].(string)
			}
		}
		if id == "" {
			id = e.newBudget(e.reqID, e.categories()["CONS"], 9_500_000, map[string]any{"kind": "revised", "allocation_id": e.area})["id"].(string)
		}
		e.fin.do("POST", "/api/v1/finance/budgets/"+id+"/submit", nil, http.StatusOK)
		e.signsBudget(c.decision, "Mancano i preventivi")
		for who, u := range map[string]*user{"il business": e.sponsor, "chi cura la richiesta": e.team, "chi guida il progetto": e.pm, "chi l'ha preparato": e.fin} {
			e.hears(who+" ("+c.decision+")", u, c.event, 9_500_000, "Mancano i preventivi")
		}
	}
}

// Un progetto approvato per più anni parte anche se le stime delle sue parti superano l'importo del primo.
func TestMultiYearBudgetCountsWhole(t *testing.T) {
	e := newFundEnv(t, "mpa")
	key, id := e.requestWithUnit("App cliente", e.dsv)
	budget := asObj(e.ask(key, "save", 10_000_000, 20_000_000, http.StatusOK)["budget"])["id"].(string)
	e.approveBudget(key, budget)
	e.project(id)
	prj := e.projectOf(id)
	e.sql(`update project_requests set carries_request_scope = true where project_id = $1`, prj)
	e.asTx(e.admin.member, false, func(tx pgx.Tx) {
		// È il fatto approved_budget del controllo «il costo pianificato sta nel budget approvato».
		st, err := demand.BudgetStateOf(t.Context(), tx, prj)
		if err != nil || st.ApprovedCents != 30_000_000 {
			t.Fatalf("vale tutti gli anni: %d %v", st.ApprovedCents, err)
		}
	})
}

// Se chi firma dà meno di quanto chiesto, chi aspetta i soldi riceve un avviso solo, che dice anche perché.
func TestMoneyAskGrantedForLessIsToldOnce(t *testing.T) {
	e := newMoneyEnv(t, "mls")
	e.decides(moreBudget(), http.StatusOK)
	less := int64(1_000_000)
	for step := e.budgetStep(); step != ""; step = e.budgetStep() {
		// L'importo si abbassa all'ultima firma: prima la richiesta è rifiutata.
		e.admin.doRaw("PUT", "/api/v1/approvals/steps/"+step+"/approved-amount", map[string]any{"approved_cents": 9_000_000 + less, "reason": "Solo il collaudo interno"})
		e.admin.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "Va bene."}, http.StatusNoContent)
	}
	if got := e.approved(); got != 9_000_000+less {
		t.Fatalf("il progetto ha i soldi approvati: %d", got)
	}
	e.hears("chi guida il progetto", e.pm, "money_granted", less, "Va bene. Solo il collaudo interno")
	e.hears("il business", e.sponsor, "money_granted", less, "Va bene. Solo il collaudo interno")
	for who, u := range map[string]*user{"chi guida il progetto": e.pm, "il business": e.sponsor} {
		if got := e.eventi(u, "budget_reduced"); len(got) != 0 {
			t.Fatalf("%s riceve due avvisi per la stessa firma: %v", who, got)
		}
	}
}
