//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Correzioni dopo l'unione:
//   - la richiesta ferma per il budget compare in «Da fare» con il motivo e il rimedio; chi non apre la
//     finanza chiede il budget e la finanza lo trova nel suo «Da fare»;
//   - la stessa persona non decide due passi dello stesso iter (nemmeno da sostituto), e chi ha
//     chiesto l'approvazione non la decide; il sostituto nello stesso iter è segnalato;
//   - «Avvia l'esecuzione» da «Da fare» porta la conferma e gli avvisi della scheda;
//   - la vista breve distingue il budget approvato da quello in preparazione;
//   - la correzione delle ore chiesta arriva come correzione, non come settimana da approvare.

// addPerson aggiunge una persona all'organizzazione di «Da fare» e la fa entrare.
func (e *dafareEnv) addPerson(name string, in tenant.MemberInput) *user {
	e.t.Helper()
	in.TenantSlug, in.Email, in.Name, in.Password = e.slug, name+"@"+e.slug+".test", strings.ToUpper(name[:1])+name[1:], testPassword
	if _, err := tenant.AddMember(context.Background(), needDB(e.t), in); err != nil {
		e.t.Fatal(err)
	}
	u := login(e.t, e.srv.URL, name+"@"+e.slug+".test", testPassword)
	e.users[name] = u
	return u
}

func (e *dafareEnv) tx(fn func(tx pgx.Tx) error) {
	e.t.Helper()
	if err := needDB(e.t).InTenant(context.Background(), e.ten.TenantID, db.TenantOpts{Finance: true}, fn); err != nil {
		e.t.Fatal(err)
	}
}

// toPrioritization porta una richiesta nuova (con sponsor e stima) fino a Prioritizzazione, presa da dm1.
func (e *dafareEnv) toPrioritization(title string) string {
	e.t.Helper()
	u := e.users
	id := u["req"].do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": u["spo"].member,
		"estimate_low_cents": 2_000_000, "estimate_high_cents": 3_000_000}, http.StatusCreated)["id"].(string)
	e.move("req", id, "Inviata", "")
	for _, to := range []string{"Triage", "Valutazione", "Prioritizzazione"} {
		e.move("dm1", id, to, "")
	}
	return id
}

func stepOfItem(it map[string]any) map[string]any {
	s, _ := it["step"].(map[string]any)
	return s
}

func gateIn(step map[string]any, key string) map[string]any {
	gs, _ := step["gates"].([]any)
	for _, g := range gs {
		if m := g.(map[string]any); m["key"] == key {
			return m
		}
	}
	return nil
}

// Punto 1: la richiesta ferma per il budget ha una via d'uscita.
func TestRichiestaFermaPerIlBudget(t *testing.T) {
	e := newDafareEnv(t)
	fin := e.addPerson("fin", tenant.MemberInput{Roles: []string{"finance"}})
	u := e.users
	id := e.toPrioritization("Portale fornitori")

	// Il responsabile la vede ferma, con il motivo e il rimedio «budget»; il resto del gruppo no.
	it := e.find("dm1", "requests", id)
	st := stepOfItem(it)
	if it == nil || it["kind"] != "approval" || st == nil || len(st["blocked"].([]any)) == 0 {
		t.Fatalf("richiesta ferma per il budget: %v", it)
	}
	g := gateIn(st, "budget_approvato")
	if g == nil || g["passed"] != false || g["remedy"].(map[string]any)["kind"] != "budget" {
		t.Fatalf("controllo del budget con il rimedio: %v", st["gates"])
	}
	if e.find("dm2", "requests", id) != nil || e.find("fin", "requests", id) != nil {
		t.Fatal("la richiesta ferma compare a chi non la segue")
	}

	// Chi non apre la finanza chiede il budget: la finanza ha l'avviso e la voce in «Da fare».
	got := u["dm1"].do("POST", "/api/v1/elements/"+id+"/budget-ask", nil, http.StatusOK)
	if got["sent"] != float64(1) || got["already"] != false {
		t.Fatalf("budget chiesto: %v", got)
	}
	if again := u["dm1"].do("POST", "/api/v1/elements/"+id+"/budget-ask", nil, http.StatusOK); again["already"] != true || again["sent"] != float64(0) {
		t.Fatalf("seconda richiesta nello stesso giorno: %v", again)
	}
	ask := e.find("fin", "requests", id)
	if ask == nil || ask["kind"] != "budget" || ask["by"] != "Dm1" || ask["note"] != "nessuno" {
		t.Fatalf("voce «Budget da preparare» per la finanza: %v", ask)
	}
	if n := e.count("fin", "requests"); n != 1 {
		t.Fatalf("conteggio della finanza: %d", n)
	}
	found := false
	for _, x := range fin.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		if m := x.(map[string]any); m["kind"] == "budget" && m["payload"].(map[string]any)["event"] == "budget_requested" {
			found = true
		}
	}
	if !found {
		t.Fatal("la finanza non ha l'avviso del budget chiesto")
	}
	if e.find("dm2", "requests", id) != nil && e.find("dm2", "requests", id)["kind"] == "budget" {
		t.Fatal("la voce del budget arriva a chi non lo prepara")
	}

	// Con il budget approvato la voce della finanza sparisce e la richiesta è pronta.
	budgetApprovato(t, id)
	if e.find("fin", "requests", id) != nil {
		t.Fatal("la voce del budget resta dopo l'approvazione")
	}
	if it := e.find("dm1", "requests", id); it == nil || len(stepOfItem(it)["blocked"].([]any)) != 0 {
		t.Fatalf("richiesta pronta dopo il budget: %v", it)
	}
	u["dm1"].do("POST", "/api/v1/elements/"+id+"/budget-ask", nil, http.StatusUnprocessableEntity)
}

// Punto 3: il passaggio importante lanciato da «Da fare» ha la conferma e gli avvisi della scheda.
func TestAvvioDaFareConConferma(t *testing.T) {
	e := newDafareEnv(t)
	u := e.users
	id := e.toPrioritization("Archivio ottico")
	budgetApprovato(t, id)
	e.move("dm1", id, "Approvazione", "")
	for _, s := range u["spo"].do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if step := s.(map[string]any); step["element_id"] == id {
			u["spo"].do("POST", "/api/v1/approvals/steps/"+step["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
		}
	}
	u["admin"].do("PUT", "/api/v1/elements/"+id+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": u["pm"].member}, http.StatusOK)
	e.setUpProject("pm", id)
	// Con il progetto già impostato, la richiesta in «Da fare» rimanda al progetto: l'avvio si fa lì.
	if it := e.find("pm", "requests", id); it == nil || it["kind"] != "project_follow" {
		t.Fatalf("la richiesta col progetto rimanda al progetto: %v", it)
	}
	// L'avviso del budget sul passo di avvio (con la conferma) si prova in budget_conditions_test.go:
	// qui la richiesta non offre più un secondo «Avvia» accanto a quello del progetto.
	e.move("pm", id, "In esecuzione", "")
}

// Chi ha deciso un passo (anche da sostituto) o ha chiesto l'approvazione non decide un altro
// passo della stessa richiesta, nemmeno tramite il suo sostituto. Il sostituto nello stesso iter è segnalato.
func TestSeparazioneDeiPassi(t *testing.T) {
	e := newDafareEnv(t)
	u := e.users
	anna, lead, spo := u["anna"], u["lead"], u["spo"]
	ctx := context.Background()
	// Due passi: lo sponsor, poi Anna.
	rules, _ := json.Marshal([]any{map[string]any{"when": map[string]any{}, "steps": []any{
		map[string]any{"approvers": []any{map[string]any{"role": "sponsor"}}},
		map[string]any{"approvers": []any{map[string]any{"member": anna.member}}},
	}}})
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update approval_policies set rules = jsonb_set(rules, '{rules}', $1::jsonb) where stage = 'Approvazione'`, string(rules))
		return err
	})
	today := time.Now().Format(time.DateOnly)
	tomorrow := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)

	// Lo sponsor è assente e nomina Anna, che decide già il passo dopo: l'avviso lo dice, prima e dopo.
	id := e.toPrioritization("Firma grafometrica")
	budgetApprovato(t, id)
	e.move("dm1", id, "Approvazione", "")
	key := u["admin"].do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)["key"].(string)
	chk := spo.do("GET", "/api/v1/me/delegations/check?to="+anna.member, nil, http.StatusOK)["warnings"].([]any)
	if len(chk) != 1 || chk[0].(map[string]any)["code"] != "shared_iter" || !strings.Contains(chk[0].(map[string]any)["params"].(map[string]any)["keys"].(string), key) {
		t.Fatalf("avviso del sostituto nello stesso iter: %v", chk)
	}
	if w := spo.do("GET", "/api/v1/me/delegations/check?to="+lead.member, nil, http.StatusOK)["warnings"].([]any); len(w) != 0 {
		t.Fatalf("avviso per un sostituto fuori dall'iter: %v", w)
	}
	created := spo.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": anna.member, "scope": "approvals", "from": today, "to": tomorrow}, http.StatusCreated)
	hasShared := false
	for _, w := range created["warnings"].([]any) {
		hasShared = hasShared || w.(map[string]any)["code"] == "shared_iter"
	}
	if !hasShared {
		t.Fatalf("avvisi della nomina: %v", created["warnings"])
	}

	steps := func(who *user) []map[string]any {
		var out []map[string]any
		for _, s := range who.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["approvals"].([]any)[0].(map[string]any)["steps"].([]any) {
			out = append(out, s.(map[string]any))
		}
		return out
	}
	inbox := func(who *user) bool {
		for _, s := range who.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if s.(map[string]any)["element_id"] == id {
				return true
			}
		}
		return false
	}
	// Anna decide il primo passo da sostituta dello sponsor.
	s1 := steps(anna)[0]
	if s1["can_decide"] != true || s1["on_behalf_of"] != "Spo" {
		t.Fatalf("primo passo da sostituta: %v", s1)
	}
	anna.do("POST", "/api/v1/approvals/steps/"+s1["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)

	// Il secondo passo è di Anna, ma ha già deciso il primo: non lo vede da decidere e non lo decide.
	s2 := steps(anna)[1]
	if s2["can_decide"] != false || s2["not_you"] != "decided" {
		t.Fatalf("secondo passo per chi ha deciso il primo: %v", s2)
	}
	if inbox(anna) {
		t.Fatal("il secondo passo è nella casella di chi ha deciso il primo")
	}
	anna.do("POST", "/api/v1/approvals/steps/"+s2["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	// Nemmeno la riassegnazione può darlo a chi ha deciso il primo passo o a chi ha chiesto l'approvazione.
	for _, m := range []string{anna.member, u["dm1"].member} {
		u["admin"].do("POST", "/api/v1/approvals/steps/"+s2["id"].(string)+"/reassign", map[string]any{"member_id": m, "reason": "prova"}, http.StatusUnprocessableEntity)
	}
	// Chi ha chiesto l'approvazione lo vede ma non lo decide.
	if s := steps(u["dm1"])[1]; s["can_decide"] != false {
		t.Fatalf("chi ha chiesto decide: %v", s)
	}

	// Il sostituto di Anna non decide al suo posto: Anna è esclusa, e lo è anche chi agisce per lei.
	anna.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": lead.member, "scope": "approvals", "from": today, "to": tomorrow}, http.StatusCreated)
	if inbox(lead) {
		t.Fatal("il secondo passo è nella casella del sostituto di chi ha deciso il primo")
	}
	if s := steps(lead)[1]; s["can_decide"] != false {
		t.Fatalf("secondo passo per il sostituto di Anna: %v", s)
	}
	lead.do("POST", "/api/v1/approvals/steps/"+s2["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)

	// Riassegnato a lui, decide in nome proprio.
	u["admin"].do("POST", "/api/v1/approvals/steps/"+s2["id"].(string)+"/reassign", map[string]any{"member_id": lead.member, "reason": "Anna ha deciso il primo passo"}, http.StatusNoContent)
	s2 = steps(lead)[1]
	if s2["can_decide"] != true || s2["on_behalf_of"] != nil {
		t.Fatalf("secondo passo riassegnato al sostituto di Anna: %v", s2)
	}
	lead.do("POST", "/api/v1/approvals/steps/"+s2["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if s := u["admin"].do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)["state"]; s != "Pianificazione" {
		t.Fatalf("fase dopo i due passi: %v", s)
	}
}

// Punto 6: la vista breve mostra l'importo approvato e, a parte, la proposta dell'esercizio dopo.
func TestBudgetApprovatoEInPreparazione(t *testing.T) {
	e := newDafareEnv(t)
	id := e.toPrioritization("Gestione flotte")
	budgetApprovato(t, id) // 10.000 € approvati
	ctx := context.Background()
	e.tx(func(tx pgx.Tx) error {
		var fy, cat, bid string
		if err := tx.QueryRow(ctx, `insert into fiscal_years (tenant_id, name, start_date, end_date) values (app_tenant(), '2091', '2091-01-01', '2091-12-31')
			returning id::text`).Scan(&fy); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select id::text from cost_categories order by code nulls last limit 1`).Scan(&cat); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `insert into budgets (tenant_id, element_id, fiscal_year_id, kind, version, status, note)
			values (app_tenant(), $1, $2, 'requested', 1, 'draft', 'Bozza 2091') returning id::text`, id, fy).Scan(&bid); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into budget_lines (tenant_id, budget_id, cost_category_id, amount_cents) values (app_tenant(), $1, $2, 450000)`, bid, cat)
		return err
	})
	b := e.users["dm1"].do("GET", "/api/v1/elements/"+id+"/summary", nil, http.StatusOK)["budget"].(map[string]any)
	p, _ := b["pending"].(map[string]any)
	if b["approved"] != true || b["approved_cents"] != float64(1_000_000) || p == nil || p["year"] != "2091" || p["total_cents"] != float64(450_000) || p["state"] != "bozza" {
		t.Fatalf("budget approvato e in preparazione: %v", b)
	}
}

// Punto 7: la correzione delle ore chiesta arriva al referente come correzione, non da approvare.
func TestCorrezioneOreInDaFare(t *testing.T) {
	e := newOndata3bEnv(t, map[string]tenant.MemberInput{
		"lead": {Roles: []string{"viewer"}},
		"dev":  {Roles: []string{"editor"}},
	})
	u := e.users
	admin, lead, dev := u["admin"], u["lead"], u["dev"]
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": lead.member}, http.StatusCreated)
	teamID := admin.do("GET", "/api/v1/work/teams", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["id"].(string)
	admin.do("PUT", "/api/v1/work/teams/"+teamID+"/members", map[string]any{"member_id": dev.member}, http.StatusOK)
	admin.do("PUT", "/api/v1/work/time/settings", map[string]any{"require_approval": true, "approver_mode": "team_lead"}, http.StatusOK)
	k := dev.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Login"}, http.StatusCreated)["key"].(string)
	mon := time.Now().AddDate(0, 0, -((int(time.Now().Weekday()) + 6) % 7))
	w1 := mon.AddDate(0, 0, -7).Format(time.DateOnly)
	day := mon.AddDate(0, 0, -6).Format(time.DateOnly)
	dev.do("PUT", "/api/v1/work/timesheet/cells", map[string]any{"week": w1, "cells": []any{map[string]any{"element": k, "date": day, "duration": "4"}}}, http.StatusOK)
	dev.do("POST", "/api/v1/work/timesheet/submit", map[string]any{"week": w1}, http.StatusOK)

	weeks := func() []map[string]any {
		var out []map[string]any
		for _, x := range lead.do("GET", "/api/v1/todo", nil, http.StatusOK)["time"].([]any) {
			if m := x.(map[string]any); m["member_id"] == dev.member {
				out = append(out, m)
			}
		}
		return out
	}
	if w := weeks(); len(w) != 1 || w[0]["kind"] != "approve" {
		t.Fatalf("settimana da approvare: %v", w)
	}
	lead.do("POST", "/api/v1/work/timesheet/decide", map[string]any{"member": dev.member, "week": w1, "approve": true}, http.StatusOK)
	dev.do("POST", "/api/v1/work/timesheet/correction", map[string]any{"week": w1, "reason": "Il martedì erano 6 ore"}, http.StatusOK)
	w := weeks()
	if len(w) != 1 || w[0]["kind"] != "correction" || w[0]["reason"] != "Il martedì erano 6 ore" || w[0]["week"] != w1 {
		t.Fatalf("richiesta di correzione in «Da fare»: %v", w)
	}
	// Riaperta come in /time: la voce sparisce.
	lead.do("POST", "/api/v1/work/timesheet/reopen", map[string]any{"member": dev.member, "week": w1, "reason": ""}, http.StatusNoContent)
	if w := weeks(); len(w) != 0 {
		t.Fatalf("dopo la riapertura: %v", w)
	}
}

// Punto 9: il progetto nato da zero, senza richieste né budget, si avvia senza l'avviso «budget non
// approvato»; le organizzazioni con il processo di prima lo ricevono come proposta, non imposto.
func TestAvvioProgettoSenzaBudget(t *testing.T) {
	e := newDafareEnv(t)
	admin := e.users["admin"]
	newProject := func(title string) string {
		return admin.do("POST", "/api/v1/projects", map[string]any{"title": title, "template": "mixed"}, http.StatusCreated)["key"].(string)
	}
	p1 := newProject("Intranet nata da zero")
	if g := gateOf(t, admin, p1, "In esecuzione", "budget_avvio"); g == nil || g["passed"] != true || g["warning"] == true {
		t.Fatalf("progetto senza richieste né budget: %v", g)
	}

	// Il processo di prima: l'avviso anche senza budget.
	const proc = "/api/v1/processes/project_standard"
	def := admin.do("GET", proc, nil, http.StatusOK)["current"].(map[string]any)
	for _, g := range def["gates"].([]any) {
		if m := g.(map[string]any); m["key"] == "budget_avvio" {
			m["condition"] = "budget_approvato: >0"
		}
	}
	admin.do("PUT", proc+"/draft", map[string]any{"definition": def, "notes": "come prima"}, http.StatusOK)
	admin.do("POST", proc+"/publish", map[string]any{"notes": "come prima"}, http.StatusOK)
	p2 := newProject("Intranet sul processo di prima")
	if g := gateOf(t, admin, p2, "In esecuzione", "budget_avvio"); g == nil || g["warning"] != true {
		t.Fatalf("sul processo di prima l'avviso c'è: %v", g)
	}
	r := admin.doRaw("GET", "/api/v1/elements/"+p2+"/process-proposals", nil)
	r.expect(t, http.StatusOK)
	var ps []map[string]any
	if err := json.Unmarshal([]byte(r.body), &ps); err != nil {
		t.Fatal(err)
	}
	var prop map[string]any
	for _, p := range ps {
		if p["key"] == "avvio_senza_budget" {
			prop = p
		}
	}
	if prop == nil || prop["can_enable"] != true || prop["ready"] != false {
		t.Fatalf("proposta dell'avvio senza budget: %v", ps)
	}
	admin.do("POST", "/api/v1/elements/"+p2+"/process-proposals/avvio_senza_budget", nil, http.StatusOK)
	if g := gateOf(t, admin, p2, "In esecuzione", "budget_avvio"); g == nil || g["warning"] == true {
		t.Fatalf("dopo la proposta niente avviso: %v", g)
	}
}

// Separazione dei passi in un'organizzazione con una sola persona attiva (per esempio un laboratorio
// personale): non c'è nessun altro a cui lasciare la decisione, quindi chi chiede l'approvazione la decide.
// Con più persone attive la stessa persona resta esclusa.
func TestSeparazioneUnaSolaPersona(t *testing.T) {
	e := newDafareEnv(t)
	u := e.users
	dm := u["dm1"]
	ctx := context.Background()
	rules, _ := json.Marshal([]any{map[string]any{"when": map[string]any{}, "steps": []any{
		map[string]any{"approvers": []any{map[string]any{"member": dm.member}}},
	}}})
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update approval_policies set rules = jsonb_set(rules, '{rules}', $1::jsonb) where stage = 'Approvazione'`, string(rules))
		return err
	})
	id := e.toPrioritization("Archivio del laboratorio")
	budgetApprovato(t, id)
	e.move("dm1", id, "Approvazione", "")
	step := func() map[string]any {
		return dm.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["approvals"].([]any)[0].(map[string]any)["steps"].([]any)[0].(map[string]any)
	}
	if s := step(); s["can_decide"] == true || s["not_you"] != "requested" {
		t.Fatalf("con più persone attive chi ha chiesto non decide: %v", s)
	}
	// Restano attivi solo il demand manager (che ha chiesto) e nessun altro.
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update members set status = 'suspended', suspended_source = 'admin' where id <> $1`, dm.member)
		return err
	})
	s := step()
	if s["can_decide"] != true {
		t.Fatalf("con una sola persona attiva chi ha chiesto decide: %v", s)
	}
	dm.do("POST", "/api/v1/approvals/steps/"+s["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
}
