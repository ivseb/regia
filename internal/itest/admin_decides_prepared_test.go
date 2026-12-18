//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// L'amministratore decide anche su ciò che ha chiesto o preparato lui, fuori dalle approvazioni di una richiesta
// (admin_decides_approvals_test.go): ore, accessi, evidenze, accettazione dei test, modifiche a quattro occhi e
// trasferimenti di budget. Per ognuno: lo trova da decidere, il server gli chiede perché, poi lo lascia fare e lo
// scrive nell'audit; chi non amministra, nello stesso caso, resta escluso.

// dUfficio esegue l'azione due volte: senza motivazione il server la chiede, con la motivazione riesce.
func dUfficio(u *user, method, path string, body any, want int) {
	u.t.Helper()
	if r := u.doRaw(method, path, body); r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.by_admin_reason") {
		u.t.Fatalf("%s %s: senza motivazione il server la chiede: %d %s", method, path, r.status, r.body)
	}
	u.conMotivo(method, path, body, "lo decido io", want)
}

// scrittiDUfficio conta le azioni d'ufficio di quel tipo nell'audit dell'organizzazione.
func scrittiDUfficio(t *testing.T, tenantID, action string) (n int) {
	t.Helper()
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = 'admin.by_admin'
		and payload->>'action' = $2`, tenantID, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAmministratoreDecideLeSueOre(t *testing.T) {
	e := newTracEnv(t)
	lista := func(v any) []any { l, _ := v.([]any); return l }
	teamID := lista(e.admin.do("GET", "/api/v1/work/teams", nil, http.StatusOK)["items"])[0].(map[string]any)["id"].(string)
	for _, m := range []map[string]any{{"member_id": e.apr.member, "lead": true}, {"member_id": e.admin.member}} {
		e.admin.do("PUT", "/api/v1/work/teams/"+teamID+"/members", m, http.StatusOK)
	}
	item := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Lavoro"}, http.StatusCreated)["key"].(string)
	lun := time.Now().AddDate(0, 0, -((int(time.Now().Weekday())+6)%7)-7)
	w, w2 := lun.Format(time.DateOnly), lun.AddDate(0, 0, -7).Format(time.DateOnly)
	e.admin.do("PUT", "/api/v1/work/time/settings", map[string]any{"require_approval": true, "approver_mode": "team_lead"}, http.StatusOK)
	pending := func(u *user, member, week string) (out []map[string]any) {
		for _, x := range lista(u.do("GET", "/api/v1/work/timesheet/pending", nil, http.StatusOK)["items"]) {
			if m := x.(map[string]any); m["member_id"] == member && m["week"] == week {
				out = append(out, m)
			}
		}
		return out
	}
	for _, u := range []*user{e.admin, e.apr} {
		for _, x := range []string{w, w2} {
			u.do("POST", "/api/v1/work/elements/"+item+"/time", map[string]any{"duration": "2h", "date": x}, http.StatusCreated)
			u.do("POST", "/api/v1/work/timesheet/submit", map[string]any{"week": x}, http.StatusOK)
		}
	}
	stato := func(week string) any {
		return e.admin.do("GET", "/api/v1/work/timesheet?week="+week, nil, http.StatusOK)["status"]
	}

	// Le sue settimane le trova da approvare e le decide.
	if len(pending(e.admin, e.admin.member, w)) != 1 || len(pending(e.apr, e.apr.member, w)) != 0 {
		t.Fatalf("settimane da approvare: %v %v", pending(e.admin, e.admin.member, w), pending(e.apr, e.apr.member, w))
	}
	if e.admin.do("GET", "/api/v1/work/timesheet?week="+w, nil, http.StatusOK)["can_decide"] != true || e.apr.do("GET", "/api/v1/work/timesheet?week="+w, nil, http.StatusOK)["can_decide"] == true {
		t.Fatal("i pulsanti sulla propria settimana: all'amministratore sì, agli altri no")
	}
	dUfficio(e.admin, "POST", "/api/v1/work/timesheet/decide", map[string]any{"member": e.admin.member, "week": w, "approve": true}, http.StatusOK)
	if stato(w) != "approved" || scrittiDUfficio(t, e.tenantID, "timesheet.decide_own") == 0 {
		t.Fatalf("settimana approvata: %v", stato(w))
	}
	// L'altra la aspetta il responsabile: dal passo del motore vale lo stesso.
	var step string
	if err := testDB.Owner.QueryRow(context.Background(), `select st.id::text from approval_requests rq join approval_steps st on st.request_id = rq.id and st.decision = 'pending'
		where rq.status = 'pending' and rq.timesheet_member_id = $1 and rq.timesheet_week = $2`, e.admin.member, w2).Scan(&step); err != nil {
		t.Fatal(err)
	}
	dUfficio(e.admin, "POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if stato(w2) != "approved" {
		t.Fatalf("settimana approvata dalle approvazioni: %v", stato(w2))
	}

	// La correzione di una settimana approvata: la chiede e la concede.
	e.admin.do("POST", "/api/v1/work/timesheet/correction", map[string]any{"week": w, "reason": "manca il giovedì"}, http.StatusOK)
	if p := pending(e.admin, e.admin.member, w); len(p) != 1 || p[0]["correction"] == nil {
		t.Fatalf("la propria correzione da decidere: %v", p)
	}
	e.admin.conMotivo("POST", "/api/v1/work/timesheet/reopen", map[string]any{"member": e.admin.member, "week": w, "reason": "manca il giovedì"}, "lo decido io", http.StatusNoContent)
	if stato(w) == "approved" {
		t.Fatal("la settimana riaperta torna da compilare")
	}

	// Chi non amministra, anche se è il responsabile, non decide la propria.
	e.apr.conMotivo("POST", "/api/v1/work/timesheet/decide", map[string]any{"member": e.apr.member, "week": w, "approve": true}, "x", http.StatusUnprocessableEntity)
}

func TestAmministratoreRivedeISuoiAccessi(t *testing.T) {
	e := newAccEnv(t)
	gest := e.createMember("gest", "access_manager")
	extra := e.createMember("extra", "tenant_admin") // un altro amministratore: così i propri ruoli si possono togliere
	_ = extra
	e.admin.do("POST", "/api/v1/admin/groups/"+e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Fornitori"}, http.StatusCreated)["id"].(string)+"/members",
		map[string]any{"member_id": e.admin.member}, http.StatusNoContent)
	c := e.admin.do("POST", "/api/v1/access-reviews", map[string]any{"kind": "regia", "title": "Revisione", "due_on": time.Now().AddDate(0, 0, 14).Format(time.DateOnly),
		"default_reviewer_id": gest.member}, http.StatusCreated)
	ref := fmt.Sprint(c["number"])
	e.admin.do("POST", "/api/v1/access-reviews/"+ref+"/launch", nil, http.StatusOK)
	base := "/api/v1/access-reviews/" + ref
	miei := func(u *user, member string) (out []map[string]any) {
		for _, it := range itemsOf(u, ref, "") {
			if it["member_id"] == member {
				out = append(out, it)
			}
		}
		return out
	}
	mine := miei(e.admin, e.admin.member)
	if len(mine) < 2 {
		t.Fatalf("voci dell'amministratore: %v", itemsOf(e.admin, ref, ""))
	}
	for _, it := range mine {
		if it["can_decide"] != true {
			t.Errorf("l'amministratore decide anche i propri accessi: %v", it)
		}
	}
	dUfficio(e.admin, "POST", base+"/decide", map[string]any{"ids": []any{mine[0]["id"]}, "decision": "keep"}, http.StatusOK)
	if scrittiDUfficio(t, e.ten.TenantID, "access.self_review") == 0 {
		t.Fatal("la revisione di sé resta scritta")
	}
	// Se li affida, e toglie davvero il proprio gruppo.
	e.admin.do("POST", base+"/reassign", map[string]any{"ids": []any{mine[1]["id"]}, "reviewer_id": e.admin.member}, http.StatusOK)
	gruppo := findItem(itemsOf(e.admin, ref, ""), "group", mine[0]["subject"].(string), "Fornitori")
	if gruppo == nil {
		t.Fatal("il gruppo dell'amministratore non è nella campagna")
	}
	e.admin.conMotivo("POST", base+"/decide", map[string]any{"ids": []any{gruppo["id"]}, "decision": "revoke", "note": "non mi serve più"}, "lo decido io", http.StatusOK)
	if it := findItem(itemsOf(e.admin, ref, ""), "group", gruppo["subject"].(string), "Fornitori"); it["outcome"] != "applied" {
		t.Fatalf("revoca del proprio gruppo: %v", it)
	}

	// Chi gestisce le revisioni senza amministrare non rivede i propri accessi, né se li affida.
	gm := miei(gest, gest.member)
	if len(gm) == 0 || gm[0]["can_decide"] == true {
		t.Fatalf("voci di chi gestisce: %v", gm)
	}
	gest.conMotivo("POST", base+"/decide", map[string]any{"ids": []any{gm[0]["id"]}, "decision": "keep"}, "x", http.StatusUnprocessableEntity)
	gest.conMotivo("POST", base+"/reassign", map[string]any{"ids": []any{gm[0]["id"]}, "reviewer_id": gest.member}, "x", http.StatusUnprocessableEntity)
}

func TestAmministratoreValidaLaSuaEvidenza(t *testing.T) {
	e := newTracEnv(t)
	e.admin.do("POST", "/api/v1/grc/starters/dora", map[string]any{"enable": true}, http.StatusCreated)
	ctl := e.admin.do("POST", "/api/v1/grc/controls", map[string]any{"title": "Backup", "text": "Backup giornalieri.", "owner_id": e.admin.member, "frequency": "quarterly",
		"kind": "corrective", "automation": "manual", "requirements": []any{map[string]any{"ref": "dora:Art. 12"}}}, http.StatusCreated)["key"].(string)
	nota := func(u *user, title string) string {
		return u.do("POST", "/api/v1/grc/evidence", map[string]any{"controls": []string{ctl}, "kind": "note", "title": title, "note": "Provato."}, http.StatusCreated)["key"].(string)
	}
	daFare := func(u *user, key string) bool {
		return strings.Contains(jsonString(u.do("GET", "/api/v1/todo", nil, http.StatusOK)), `"`+key+`"`)
	}
	ev := nota(e.admin, "Nota dell'amministratore")
	if d := e.admin.do("GET", "/api/v1/grc/evidence/"+ev, nil, http.StatusOK); d["can"].(map[string]any)["validate"] != true {
		t.Fatalf("il comando per validare c'è: %v", d["can"])
	}
	// Nessun altro segue la conformità: tocca a lui.
	if !daFare(e.admin, ev) {
		t.Fatal("l'evidenza dell'amministratore è tra le sue cose da fare")
	}
	dUfficio(e.admin, "POST", "/api/v1/grc/evidence/"+ev+"/validate", map[string]any{}, http.StatusOK)
	if st := e.admin.do("GET", "/api/v1/grc/evidence/"+ev, nil, http.StatusOK)["status"]; st != "valid" || scrittiDUfficio(t, e.tenantID, "evidence.validate_own") == 0 {
		t.Fatalf("evidenza validata: %v", st)
	}
	// Chi segue la conformità senza amministrare non valida la propria.
	if _, err := tenant.AddMember(context.Background(), testDB, tenant.MemberInput{TenantSlug: e.slug, Email: "co@" + e.slug + ".test", Name: "co", Password: testPassword,
		Roles: []string{"compliance_officer"}}); err != nil {
		t.Fatal(err)
	}
	co := login(t, e.url, "co@"+e.slug+".test", testPassword)
	ev = nota(co, "Nota della compliance")
	if daFare(co, ev) || co.do("GET", "/api/v1/grc/evidence/"+ev, nil, http.StatusOK)["can"].(map[string]any)["validate"] == true {
		t.Fatal("chi carica non valida")
	}
	co.conMotivo("POST", "/api/v1/grc/evidence/"+ev+"/validate", map[string]any{}, "x", http.StatusUnprocessableEntity)
}

func TestAmministratoreAccettaITest(t *testing.T) {
	e := newTracEnv(t)
	const base = "/api/v1/testing"
	lista := func(v any) []any { l, _ := v.([]any); return l }
	pk := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale", "template": "mixed"}, http.StatusCreated)["key"].(string)
	titolare := func(m string) {
		e.admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/business_owner", map[string]any{"reason": "prova", "member_id": m}, http.StatusOK)
	}
	ciclo := func(nome string) (string, map[string]any) {
		story := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": nome}, http.StatusCreated)
		c := e.admin.do("POST", base+"/cases", map[string]any{"space": "WEB", "verifies": []any{story["key"]}, "title": nome, "steps": []any{map[string]any{"action": "Fai", "expected": "Succede"}}}, http.StatusCreated)["key"].(string)
		id := e.admin.do("POST", base+"/cycles", map[string]any{"name": nome, "version": "1.0.0", "kind": "accettazione", "project": pk}, http.StatusCreated)["id"].(string)
		e.admin.do("POST", base+"/cycles/"+id+"/items", map[string]any{"cases": []string{c}, "assignee": e.tester.member}, http.StatusOK)
		it := lista(e.admin.do("GET", base+"/cycles/"+id, nil, http.StatusOK)["items"])[0].(map[string]any)["id"].(string)
		rn := e.tester.do("POST", base+"/items/"+it+"/runs", nil, http.StatusOK)["id"].(string)
		e.tester.do("PUT", base+"/runs/"+rn+"/steps/1", map[string]any{"status": "passed"}, http.StatusOK)
		e.tester.do("POST", base+"/runs/"+rn+"/finish", map[string]any{}, http.StatusOK)
		e.admin.do("POST", base+"/cycles/"+id+"/acceptance", nil, http.StatusOK)
		return id, e.admin.do("GET", base+"/cycles/"+id, nil, http.StatusOK)["acceptance"].(map[string]any)
	}
	stato := func(id string) any {
		return e.admin.do("GET", base+"/cycles/"+id, nil, http.StatusOK)["acceptance"].(map[string]any)["status"]
	}
	// Firma il business: l'amministratore che l'ha chiesta la trova da firmare lo stesso. Poi il caso in cui è lui il business.
	for nome, chi := range map[string]string{"Firma un altro": e.ref.member, "Firmo io": e.admin.member} {
		titolare(chi)
		id, a := ciclo(nome)
		step, _ := a["step_id"].(string)
		if step == "" {
			t.Fatalf("%s: manca «Apri e firma»: %v", nome, a)
		}
		if f := e.admin.do("GET", "/api/v1/approvals/steps/"+step+"/signature", nil, http.StatusOK); f["kind"] != "test_acceptance" || f["decided"] != nil {
			t.Fatalf("%s: la pagina da firmare: %v", nome, f)
		}
		dUfficio(e.admin, "POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
		if stato(id) != "signed" {
			t.Fatalf("%s: %v", nome, stato(id))
		}
	}
	// Chi non amministra e l'ha chiesta non firma.
	titolare(e.qa.member)
	id, _ := ciclo("Chiesta da chi prova")
	e.qa.do("GET", base+"/cycles/"+id, nil, http.StatusOK)
	if a := e.tester.do("GET", base+"/cycles/"+id, nil, http.StatusOK)["acceptance"].(map[string]any); a["step_id"] != nil {
		t.Fatalf("chi non firma non ha il comando: %v", a)
	}
}

func TestAmministratoreEQuattroOcchi(t *testing.T) {
	e := newRespEnv(t, map[string]tenant.MemberInput{"prima": {Roles: []string{"viewer"}}, "seconda": {Roles: []string{"viewer"}}})
	prima, adm := e.as("prima"), e.adm
	var gate string
	for _, it := range asList(adm.do("GET", "/api/v1/approval-policies", nil, http.StatusOK)["items"]) {
		if asObj(it)["area"] == "process" {
			gate = asObj(it)["id"].(string)
		}
	}
	e.assign("approvals", "approval_policy", gate, map[string]any{"member_id": e.ids["prima"]})
	e.assign("approvals", "approval_policy", gate, map[string]any{"member_id": e.ids["seconda"]})
	url := "/api/v1/approval-policies/" + gate
	proponi := func(esito string) string {
		det := adm.do("GET", url, nil, http.StatusOK)
		out := asObj(asObj(det["rules"])["outcomes"])
		return prima.do("PUT", url, map[string]any{"version": det["version"], "rules": map[string]any{
			"outcomes": map[string]any{"approve": esito, "reject": out["reject"], "defer": out["defer"]}, "rules": asObj(det["rules"])["rules"]}}, http.StatusAccepted)["proposal_id"].(string)
	}
	vista := func(u *user, id string) map[string]any {
		return u.do("GET", "/api/v1/config-proposals/"+id, nil, http.StatusOK)
	}

	// La proposta di un altro: l'amministratore l'approva o la ritira.
	id := proponi("Prioritizzazione")
	if v := vista(adm, id); v["can_approve"] != true || v["can_withdraw"] != true {
		t.Fatalf("comandi dell'amministratore: %v", v)
	}
	if v := vista(prima, id); v["can_approve"] != false {
		t.Fatalf("chi prepara non approva: %v", v)
	}
	prima.conMotivo("POST", "/api/v1/config-proposals/"+id+"/approve", nil, "x", http.StatusForbidden)
	adm.conMotivo("POST", "/api/v1/config-proposals/"+id+"/withdraw", nil, "da rifare", http.StatusOK)
	if st := vista(adm, id)["status"]; st != "withdrawn" {
		t.Fatalf("ritirata d'ufficio: %v", st)
	}

	// La sua: l'ha preparata prima di diventare amministratore, e se l'approva.
	id = proponi("Prioritizzazione")
	if _, err := testDB.Owner.Exec(context.Background(), `insert into role_assignments (tenant_id, role_id, member_id)
		select r.tenant_id, r.id, m.id from roles r join members m on m.tenant_id = r.tenant_id where r.key = 'tenant_admin' and m.id = $1`, e.ids["prima"]); err != nil {
		t.Fatal(err)
	}
	prima = e.as("prima")
	if v := vista(prima, id); v["can_approve"] != true {
		t.Fatalf("amministra: può approvare la sua: %v", v)
	}
	if n := asObj(prima.do("GET", "/api/v1/todo/count", nil, http.StatusOK))["config_changes"]; n != float64(1) {
		t.Fatalf("la trova tra le cose da fare: %v", n)
	}
	prima.conMotivo("POST", "/api/v1/config-proposals/"+id+"/approve", nil, "lo decido io", http.StatusOK)
	if st := vista(prima, id)["status"]; st != "approved" {
		t.Fatalf("approvata: %v", st)
	}
}

func TestAmministratoreApprovaISuoiTrasferimenti(t *testing.T) {
	e := newBudgetEnv(t, "btam")
	period, ids := e.baseTree()
	dem, _ := e.request("Una richiesta che non c'entra")
	chiedi := func(u *user) map[string]any {
		return u.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": ids["dev"], "to_allocation_id": ids["inf"], "amount_cents": 100_000, "reason": "Spostamento"}, http.StatusCreated)
	}
	riga := func(u *user, id any) map[string]any {
		return vociDi(u.do("GET", "/api/v1/budget/transfers?period_id="+period, nil, http.StatusOK)["items"], "id", id.(string))[0]
	}
	passo := func(u *user, id any) map[string]any {
		l, _ := asObj(riga(u, id)["approval"])["steps"].([]any)
		if len(l) != 1 {
			t.Fatalf("passo del trasferimento: %v", riga(u, id))
		}
		return l[0].(map[string]any)
	}
	posta := func(u *user, step any) []map[string]any {
		return vociDi(u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"], "step_id", step.(string))
	}
	avvisi := func(u *user, event string) (n int) {
		for _, x := range asList(u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
			p := asObj(asObj(x)["payload"])
			ev, _ := p["event"].(string)
			if asObj(x)["kind"] == "approval" && ev == event && p["title"] == "Sviluppo → Infrastruttura" && asObj(x)["read_at"] == nil {
				n++
			}
		}
		return n
	}
	// Decide il responsabile dell'area: l'amministratore che l'ha chiesto lo decide dal budget per area, d'ufficio. La
	// richiesta che c'era già non c'entra: resta libera e senza approvazioni.
	r := chiedi(e.admin)
	if r["status"] != "pending" || r["approval_element"] != nil {
		t.Fatalf("trasferimento da approvare: %v", r)
	}
	if a := asList(e.admin.do("GET", "/api/v1/elements/"+dem, nil, http.StatusOK)["approvals"]); len(a) != 0 {
		t.Fatalf("la richiesta estranea non porta il trasferimento: %v", a)
	}
	s := passo(e.admin, r["id"])
	if s["can_decide"] != true || s["by_admin"] != true || len(posta(e.admin, s["id"])) != 0 {
		t.Fatalf("passo per l'amministratore: %v", s)
	}
	if d := posta(e.area, s["id"]); len(d) != 1 || d[0]["title"] != "Sviluppo → Infrastruttura" || d[0]["element_key"] != "" || avvisi(e.area, "") != 1 {
		t.Fatalf("al responsabile dell'area: %v", d)
	}
	decisioni := asList(e.area.do("GET", "/api/v1/todo", nil, http.StatusOK)["decisions"])
	if d := vociDi(decisioni, "step_id", s["id"].(string)); len(d) != 1 || asObj(d[0]["context"])["reason"] != "Spostamento" {
		t.Fatalf("in «Da fare»: %v", decisioni)
	}
	if c := jsonString(e.admin.do("GET", "/api/v1/todo", nil, http.StatusOK)["waiting"]); !strings.Contains(c, "Sviluppo → Infrastruttura") {
		t.Fatalf("in attesa di altri: %v", c)
	}
	if o := jsonString(e.admin.do("GET", "/api/v1/approvals/open", nil, http.StatusOK)["items"]); !strings.Contains(o, "Sviluppo → Infrastruttura") {
		t.Fatalf("tra le approvazioni aperte: %v", o)
	}
	decidi := func(u *user, id any, want int) {
		u.conMotivo("POST", "/api/v1/approvals/steps/"+id.(string)+"/decision", map[string]any{"decision": "approved"}, "lo decido io", want)
	}
	e.area.do("POST", "/api/v1/approvals/steps/"+s["id"].(string)+"/decision", map[string]any{"decision": "approved_with_conditions", "conditions": "Una"}, http.StatusUnprocessableEntity)
	dUfficio(e.admin, "POST", "/api/v1/approvals/steps/"+s["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if st := riga(e.admin, r["id"]); st["status"] != "approved" || st["approval"] != nil || avvisi(e.area, "by_admin_approved") != 1 || avvisi(e.area, "") != 0 {
		t.Fatalf("trasferimento approvato, e chi doveva deciderlo lo sa: %v", st)
	}
	// Sollecito e ritiro funzionano anche senza un elemento.
	r = chiedi(e.fin)
	e.fin.do("POST", "/api/v1/approvals/requests/"+r["approval_request_id"].(string)+"/remind", nil, http.StatusOK)
	// Chi l'ha chiesto e non amministra non lo decide.
	s = passo(e.fin, r["id"])
	if s["can_decide"] == true || avvisi(e.area, "reminder") != 1 {
		t.Fatalf("chi ha chiesto non decide: %v", s)
	}
	decidi(e.fin, s["id"], http.StatusForbidden)
	e.fin.do("POST", "/api/v1/approvals/requests/"+r["approval_request_id"].(string)+"/withdraw", map[string]any{"reason": "Non serve"}, http.StatusNoContent)
	if st := riga(e.fin, r["id"]); st["status"] == "pending" || st["status"] == "approved" || avvisi(e.area, "withdrawn") != 1 {
		t.Fatalf("ritirato: %v", st)
	}
	// Il responsabile lo decide da sé, e lo respinge.
	r = chiedi(e.admin)
	e.area.do("POST", "/api/v1/approvals/steps/"+passo(e.area, r["id"])["id"].(string)+"/decision", map[string]any{"decision": "rejected", "comment": "No"}, http.StatusNoContent)
	if st := riga(e.admin, r["id"])["status"]; st != "rejected" {
		t.Fatalf("respinto: %v", st)
	}
}

// Nessuna regola di approvazione per il budget: non c'è nessuno da aspettare, quindi «invia» lo approva subito, per
// chiunque prepari i budget. Lo stesso se la regola che vale per quell'importo non ha passi.
func TestBudgetSenzaRegoleDiApprovazione(t *testing.T) {
	for nome, sql := range map[string]string{
		"spenta": `update approval_policies set active = false where stage in ('@budget', '@budget_transfer')`,
		"tolta":  `update approval_policies set stage = '@budget_di_prima', active = false where stage = '@budget'`,
		"vuota":  `update approval_policies set rules = jsonb_set(rules, '{rules}', '[{"when": {}, "steps": []}]') where stage = '@budget'`,
	} {
		t.Run(nome, func(t *testing.T) {
			e := newBudgetEnv(t, "bsre")
			e.baseTree()
			if err := e.d.InTenant(context.Background(), e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
				_, err := tx.Exec(context.Background(), sql)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			for _, u := range []*user{e.admin, e.fin} {
				key, id := e.budgetInviato(u, "Nessuna regola", e.sponsor.member)
				if st := u.do("GET", "/api/v1/finance/budgets/"+id, nil, http.StatusOK)["status"]; st != "approved" {
					t.Fatalf("senza regole si approva inviandolo: %v", st)
				}
				if a := u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"]; len(a.([]any)) != 0 {
					t.Fatalf("nessuna approvazione da aspettare: %v", a)
				}
			}
		})
	}
}
