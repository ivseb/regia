//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// approvalCamp è la campagna di closingEnv con chi la gestisce (senza i permessi della finanza) e un membro dell'organo che
// decide sul fondo. La richiesta con il budget scritto è arrivata dove il processo chiede l'approvazione.
type approvalCamp struct {
	*closingEnv
	keeper, boss *user
}

func newApprovalCamp(t *testing.T) *approvalCamp {
	a := &approvalCamp{closingEnv: newClosingEnv(t)}
	add := func(name, roles string) *user {
		email := name + "@" + a.slug + ".test"
		if _, err := tenant.AddMember(t.Context(), a.d, tenant.MemberInput{TenantSlug: a.slug, Email: email, Name: name, Password: testPassword,
			Roles: strings.Split(roles, ",")}); err != nil {
			t.Fatal(err)
		}
		return login(t, a.url, email, testPassword)
	}
	a.keeper, a.boss = add("keeper", "campaign_manager"), add("boss", "viewer")
	if _, err := testDB.Owner.Exec(t.Context(), `insert into governance_body_members (tenant_id, body_id, member_id) values ($1, $2, $3)`, a.tenantID, a.body, a.boss.member); err != nil {
		t.Fatal(err)
	}
	a.toPriority(a.written)
	return a
}

// toPriority porta la richiesta fino alla fase prima dell'approvazione.
func (a *approvalCamp) toPriority(key string) {
	a.t.Helper()
	for _, to := range []string{"Triage", "Valutazione", "Prioritizzazione"} {
		a.admin.do("POST", "/api/v1/elements/"+a.ids[key]+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
}

func (a *approvalCamp) close(approval any) map[string]any {
	a.t.Helper()
	return asObj(a.admin.do("POST", a.camp+"/close", map[string]any{"note": "La seduta è finita prima", "approval": approval}, http.StatusOK)["campaign"])
}

func (a *approvalCamp) byBody() map[string]any {
	return map[string]any{"decider": "body", "id": a.body, "move_to": "Approvazione"}
}

// decides fa decidere all'organo la campagna e restituisce ciò che aveva letto prima.
func (a *approvalCamp) decides(decision string) map[string]any {
	a.t.Helper()
	items := asList(a.boss.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"])
	if len(items) != 1 || asObj(items[0])["approval_subject"] != "campaign" {
		a.t.Fatalf("una decisione sola per tutta la campagna: %v", items)
	}
	step := "/api/v1/approvals/steps/" + asObj(items[0])["step_id"].(string)
	a.mk.do("GET", step+"/campaign", nil, http.StatusForbidden)
	review := a.boss.do("GET", step+"/campaign", nil, http.StatusOK)
	a.boss.do("POST", step+"/decision", map[string]any{"decision": decision, "comment": "Deciso in seduta"}, http.StatusNoContent)
	return review
}

func (a *approvalCamp) budget(key string) (status string, cents, later int64, note string) {
	a.t.Helper()
	b := asObj(a.sheet(key)["budget"])
	note, _ = b["decision_note"].(string)
	status, _ = b["status"].(string)
	return status, i64(b["total_cents"]), i64(b["later_cents"]), note
}

func (a *approvalCamp) page() (campaign, approval map[string]any) {
	a.t.Helper()
	campaign = a.keeper.do("GET", a.camp, nil, http.StatusOK)
	return campaign, asObj(campaign["approval"])
}

// told è il testo dell'avviso più recente con quell'evento.
func (a *approvalCamp) told(u *user, event string) string {
	a.t.Helper()
	for _, it := range asList(u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		if asObj(asObj(it)["payload"])["event"] == event {
			return fmt.Sprint(asObj(it)["text"])
		}
	}
	return ""
}

// Una firma sola vale per i budget e per il passaggio di fase di tutte; chi non è pronto resta indietro con il motivo, e quando
// lo è non chiede altre firme finché sta in ciò che si è deciso.
func TestCampaignApprovedOnceForAll(t *testing.T) {
	a := newApprovalCamp(t)
	if ch := a.admin.do("GET", a.camp+"/approval", nil, http.StatusOK); ch["body"] != a.body || ch["free"] != true {
		t.Fatalf("si propone l'organo del fondo: %v", ch)
	}
	x := a.close(a.byBody())
	if ap := asObj(x["approval"]); asObj(ap["request"])["status"] != "pending" || ap["approved_at"] != nil || ap["move_to"] != "Approvazione" {
		t.Fatalf("la campagna aspetta l'organo: %v", ap)
	}
	if text := a.told(a.sponsor, "campaign_won"); !strings.Contains(text, "Vale quando la campagna è approvata") {
		t.Fatalf("chi ha vinto sa che manca ancora la decisione: %q", text)
	}
	if status, _, _, _ := a.budget(a.written); status != "draft" || state(t, a.admin, a.written) != "Prioritizzazione" {
		t.Fatalf("finché non si decide non parte niente: %v", status)
	}
	if r := a.ask(a.estimated, "send", 9_000_000, 0, http.StatusUnprocessableEntity); r["code"] != "validation.finance.budget_in_campaign" {
		t.Fatalf("il budget si decide con la campagna: %v", r)
	}
	a.refuses(a.admin, "/approval", a.byBody(), "validation.campagna.approval_pending")
	a.refuses(a.admin, "/reopen", map[string]any{"reason": "Ci ripenso"}, "validation.campagna.reopen_pending")

	r := a.decides("approved")
	if i64(r["amount_cents"]) != 24_000_000 || len(asList(r["requests"])) != 2 || i64(r["left_out"]) != 1 || r["fund"] != "Fondo progetti" {
		t.Fatalf("chi decide legge quante richieste e quanti soldi: %v", r)
	}
	if status, cents, later, note := a.budget(a.written); status != "approved" || cents != 15_000_000 || later != 0 || !strings.Contains(note, "«Campagna 2098»") {
		t.Fatalf("il budget è approvato per l'importo deciso: %v %v %v %q", status, cents, later, note)
	}
	if s := state(t, a.admin, a.written); s != "Pianificazione" {
		t.Fatalf("il passaggio è già deciso: %q", s)
	}
	_, ap := a.page()
	if left := asList(ap["left"]); len(left) != 1 || asObj(left[0])["key"] != a.estimated || asObj(left[0])["code"] != "validation.finance.campaign_no_budget" {
		t.Fatalf("resta indietro solo chi non ha il budget: %v", ap["left"])
	}
	a.refuses(a.admin, "/reopen", map[string]any{"reason": "Ci ripenso"}, "validation.campagna.reopen_approved")
	a.refuses(a.admin, "/approval", a.byBody(), "validation.campagna.approval_done")

	a.ask(a.estimated, "send", 9_000_000, 0, http.StatusOK)
	if status, _, _, _ := a.budget(a.estimated); status != "approved" {
		t.Fatalf("dentro l'importo deciso non serve un'altra firma: %v", status)
	}
	a.toPriority(a.estimated)
	a.toGate(a.estimated)
	if s := state(t, a.admin, a.estimated); s != "Pianificazione" {
		t.Fatalf("anche arrivando dopo, il passaggio è già deciso: %q", s)
	}
	if _, ap := a.page(); len(asList(ap["left"])) != 0 {
		t.Fatalf("nessuno è più indietro: %v", ap["left"])
	}
	a.secondRoundNeedsSignature()
}

func (a *approvalCamp) toGate(key string) {
	a.t.Helper()
	a.admin.do("POST", "/api/v1/elements/"+a.ids[key]+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
}

// secondRoundNeedsSignature: la decisione della campagna vale per un passaggio solo.
func (a *approvalCamp) secondRoundNeedsSignature() {
	a.t.Helper()
	a.approvalMode("separate")
	if _, err := testDB.Owner.Exec(a.t.Context(), `update elements e set state_id = o.id from options o where e.id = $1 and o.tenant_id = e.tenant_id and o.name = 'Prioritizzazione'`, a.ids[a.estimated]); err != nil {
		a.t.Fatal(err)
	}
	a.toGate(a.estimated)
	if s := state(a.t, a.admin, a.estimated); s != "Approvazione" {
		a.t.Fatalf("tornata indietro, si decide di nuovo: %q", s)
	}
}

// Una campagna già chiusa si approva anche dopo: chi aspettava la sua firma non l'aspetta più, e chi chiede più di quanto
// deciso tiene la sua.
func TestClosedCampaignApprovedAfterwards(t *testing.T) {
	a := newApprovalCamp(t)
	a.approvalMode("separate")
	a.close(nil)
	s := a.ask(a.written, "send", 15_000_000, 0, http.StatusOK)
	a.signBudget(a.written, asObj(s["budget"])["id"].(string))
	a.toGate(a.written)
	a.ask(a.estimated, "send", 10_000_000, 0, http.StatusOK)
	if s := state(t, a.admin, a.written); s != "Approvazione" {
		t.Fatalf("senza una decisione per tutte, ognuna aspetta la sua: %q", s)
	}
	a.admin.do("POST", a.camp+"/approval", map[string]any{"decider": "self", "move_to": "Approvazione"}, http.StatusOK)
	if s := state(t, a.admin, a.written); s != "Pianificazione" {
		t.Fatalf("la firma che aspettava non serve più: %q", s)
	}
	if n := len(asList(a.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"])); n > 1 {
		t.Fatalf("allo sponsor resta al più il budget che chiede di più: %d", n)
	}
	if status, _, _, _ := a.budget(a.estimated); status != "submitted" {
		t.Fatalf("100.000 € su 90.000 decisi: resta la sua firma: %v", status)
	}
	x, ap := a.page()
	if x["status"] != "closed" || ap["approved_by"] == "" || ap["request"] != nil || len(asList(ap["left"])) != 1 {
		t.Fatalf("la pagina dice chi ha deciso e chi è indietro: %v", ap)
	}
}

// Un no lascia la campagna chiusa: chi l'aveva chiesta lo sa, può riaprirla o chiedere di nuovo, e può ritirare la domanda.
func TestCampaignRefusedOrWithdrawn(t *testing.T) {
	a := newApprovalCamp(t)
	a.close(nil)
	a.keeper.do("POST", a.camp+"/approval", a.byBody(), http.StatusOK)
	a.decides("rejected")
	if text := a.told(a.keeper, "campaign_decided"); !strings.Contains(text, "non è stata approvata: Deciso in seduta") {
		t.Fatalf("chi l'aveva chiesta sa che cosa è successo: %q", text)
	}
	if status, _, _, _ := a.budget(a.written); status != "draft" || state(t, a.admin, a.written) != "Prioritizzazione" {
		t.Fatalf("un no non tocca le richieste: %v", status)
	}
	_, ap := a.page()
	if asObj(ap["request"])["status"] != "rejected" || ap["approved_at"] != nil {
		t.Fatalf("la pagina racconta il no: %v", ap)
	}
	a.keeper.do("POST", a.camp+"/approval", a.byBody(), http.StatusOK)
	_, ap = a.page()
	req := asObj(ap["request"])
	if req["can_withdraw"] != true {
		t.Fatalf("chi gestisce la campagna può ritirarla: %v", req)
	}
	a.keeper.do("POST", "/api/v1/approvals/requests/"+req["id"].(string)+"/withdraw", map[string]any{"reason": "Mancava una richiesta"}, http.StatusNoContent)
	if x := a.keeper.do("POST", a.camp+"/reopen", map[string]any{"reason": "Mancava una richiesta"}, http.StatusOK); x["status"] != "open" || x["approval"] != nil {
		t.Fatalf("ritirata la domanda, la campagna si riapre: %v", x["approval"])
	}
}

// Chi gestisce solo la campagna non si sceglie chi firma i soldi: la porta all'organo del fondo.
func TestCampaignDeciderIsNotFree(t *testing.T) {
	a := newApprovalCamp(t)
	a.close(nil)
	other := a.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": "Comitato operativo", "kind": "steering_committee"}, http.StatusCreated)["id"].(string)
	if ch := a.keeper.do("GET", a.camp+"/approval", nil, http.StatusOK); ch["free"] != false || len(asList(ch["bodies"])) != 1 {
		t.Fatalf("può scegliere solo l'organo del fondo: %v", ch)
	}
	a.refuses(a.keeper, "/approval", map[string]any{"decider": "self"}, "validation.campagna.decider_finance")
	a.refuses(a.keeper, "/approval", map[string]any{"decider": "member", "id": a.keeper.member}, "validation.campagna.decider_finance")
	a.refuses(a.keeper, "/approval", map[string]any{"decider": "body", "id": other}, "validation.campagna.decider_fund")
	a.sponsor.do("POST", a.camp+"/approval", a.byBody(), http.StatusForbidden)
	a.admin.do("POST", a.camp+"/approval", map[string]any{"decider": "body", "id": a.body, "move_to": "Respinta"}, http.StatusUnprocessableEntity)
}
