//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Ambiente: demand e finanza, con il
// demand manager e il PMO nei loro gruppi, uno sponsor, la finanza e un curioso che può leggere.
type ondataEnv struct {
	t                                 *testing.T
	d                                 *db.DB
	tenantID                          string
	ap                                *approval.Service
	admin, dm, pmo, sponsor, fin, cur *user
}

func newOndataEnv(t *testing.T, prefix string) *ondataEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ondata " + prefix, AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, finance.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"dm":      {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"pmo":     {Roles: []string{"editor"}, Groups: []string{"PMO"}},
		"sponsor": {Roles: []string{"viewer"}},
		"fin":     {Roles: []string{"editor", "finance"}},
		"cur":     {Roles: []string{"editor"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	l := func(n string) *user { return login(t, srv.URL, n+"@"+slug+".test", testPassword) }
	return &ondataEnv{t: t, d: d, tenantID: ten.TenantID, ap: ap,
		admin: l("admin"), dm: l("dm"), pmo: l("pmo"), sponsor: l("sponsor"), fin: l("fin"), cur: l("cur")}
}

// tx esegue fn nel tenant come piattaforma (per preparare o leggere dati che l'API non espone).
func (e *ondataEnv) tx(fn func(tx pgx.Tx) error) {
	e.t.Helper()
	if err := e.d.InTenant(context.Background(), e.tenantID, db.TenantOpts{Finance: true}, fn); err != nil {
		e.t.Fatal(err)
	}
}

// request apre una richiesta del demand manager con lo sponsor e la porta in Prioritizzazione con la stima.
func (e *ondataEnv) request(title string, highCents int64) (key, id string) {
	e.t.Helper()
	r := e.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": e.sponsor.member}, http.StatusCreated)
	key, id = r["key"].(string), r["id"].(string)
	for _, to := range []string{"Inviata", "Triage", "Valutazione"} {
		e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	e.dm.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_low_cents": highCents / 2, "estimate_high_cents": highCents}, http.StatusNoContent)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Prioritizzazione"}, http.StatusOK)
	return key, id
}

func (e *ondataEnv) approvals(u *user, key string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, a := range u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"].([]any) {
		out = append(out, a.(map[string]any))
	}
	return out
}

// notices sono le notifiche della persona per tipo ed evento («approval/withdrawn», «phase/»).
func (e *ondataEnv) notices(u *user) map[string]map[string]any {
	e.t.Helper()
	out := map[string]map[string]any{}
	for _, n := range u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		m := n.(map[string]any)
		p, _ := m["payload"].(map[string]any)
		ev, _ := p["event"].(string)
		k := m["kind"].(string) + "/" + ev
		if _, seen := out[k]; !seen {
			out[k] = p
		}
	}
	return out
}

// Un'approvazione chiesta per errore si ritira. Possono farlo chi l'ha chiesta, il demand manager e
// il PMO, con una motivazione; la richiesta torna alla fase precedente e chi doveva decidere lo sa.
// Lo stesso comando vale per i budget inviati e per i trasferimenti.
func TestApprovalWithdrawal(t *testing.T) {
	e := newOndataEnv(t, "ritiro")
	key, id := e.request("Portale fornitori", 4_000_000)
	budgetApprovato(t, id) // si chiede l'approvazione con il budget approvato
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione", "comment": "pronta per lo sponsor"}, http.StatusOK)

	// Chi può ritirarla lo vede; lo sponsor (decide) e un curioso no.
	ar := e.approvals(e.dm, key)[0]
	if ar["status"] != "pending" || ar["can_withdraw"] != true || ar["can_remind"] != true || ar["requested_by"] != "dm" || ar["subject"] != "stage_gate" {
		t.Fatalf("richiesta di approvazione vista dal demand manager: %v", ar)
	}
	if a := e.approvals(e.pmo, key)[0]; a["can_withdraw"] != true {
		t.Fatalf("il PMO non può ritirarla: %v", a)
	}
	for _, u := range []*user{e.sponsor, e.cur} {
		if a := e.approvals(u, key)[0]; a["can_withdraw"] != false {
			t.Fatalf("può ritirarla chi non dovrebbe: %v", a)
		}
	}
	reqID := ar["id"].(string)
	path := "/api/v1/approvals/requests/" + reqID + "/withdraw"
	e.cur.do("POST", path, map[string]any{"reason": "per gioco"}, http.StatusForbidden)
	e.sponsor.do("POST", path, map[string]any{"reason": "non mi va"}, http.StatusForbidden)
	if got := e.pmo.do("POST", path, map[string]any{"reason": "  "}, http.StatusUnprocessableEntity); got["field"] != "reason" {
		t.Fatalf("motivazione vuota: %v", got)
	}
	e.dm.do("POST", "/api/v1/approvals/requests/00000000-0000-0000-0000-000000000000/withdraw", map[string]any{"reason": "x"}, http.StatusNotFound)

	// Lo sponsor ha il passo nella posta; il PMO ritira: la richiesta torna in Prioritizzazione.
	if n := len(e.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)); n != 1 {
		t.Fatalf("posta dello sponsor prima del ritiro: %d", n)
	}
	e.pmo.do("POST", path, map[string]any{"reason": "manca il budget approvato"}, http.StatusNoContent)
	if s := state(t, e.dm, key); s != "Prioritizzazione" {
		t.Fatalf("dopo il ritiro la richiesta è in %q", s)
	}
	ar = e.approvals(e.dm, key)[0]
	if ar["status"] != "cancelled" || ar["can_withdraw"] != false {
		t.Fatalf("richiesta ritirata: %v", ar)
	}
	for _, st := range ar["steps"].([]any) {
		if d := st.(map[string]any)["decision"]; d != "skipped" {
			t.Fatalf("passo dopo il ritiro: %v", d)
		}
	}
	if n := len(e.sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)); n != 0 {
		t.Fatalf("posta dello sponsor dopo il ritiro: %d", n)
	}
	// Lo sponsor riceve l'avviso con la motivazione; chi segue la richiesta vede il passaggio con il commento.
	if p := e.notices(e.sponsor)["approval/withdrawn"]; p == nil || p["reason"] != "manca il budget approvato" {
		t.Fatalf("avviso di ritiro allo sponsor: %v", e.notices(e.sponsor))
	}
	if p := e.notices(e.dm)["phase/"]; p == nil || p["withdrawn"] != true || p["to"] != "Prioritizzazione" || p["comment"] != "manca il budget approvato" {
		t.Fatalf("avviso di fase al demand manager: %v", p)
	}
	// Una seconda volta non si ritira; la richiesta si può chiedere di nuovo.
	e.pmo.do("POST", path, map[string]any{"reason": "di nuovo"}, http.StatusConflict)
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	if a := e.approvals(e.dm, key); len(a) != 2 || a[0]["status"] != "pending" {
		t.Fatalf("approvazione chiesta di nuovo: %v", a)
	}
	// Storia e registro.
	found := false
	for _, a := range e.dm.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		if m["kind"] == "approval" && m["field_key"] == "withdrawn" {
			added := m["added"].(map[string]any)
			found = added["reason"] == "manca il budget approvato" && added["to"] == "Prioritizzazione"
		}
	}
	if !found {
		t.Fatal("la storia non registra il ritiro")
	}
	var audits int
	if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = 'approval.withdraw' and entity_id = $2`,
		e.tenantID, reqID).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("registro del ritiro: %d %v", audits, err)
	}

	// Budget: la finanza ritira la versione inviata, che torna in bozza.
	fy := e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cats := map[string]string{}
	for _, c := range e.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	b := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 3_000_000}}}, http.StatusCreated)
	bid := b["id"].(string)
	b = e.fin.do("POST", "/api/v1/finance/budgets/"+bid+"/submit", nil, http.StatusOK)
	if b["status"] != "submitted" || b["approval_request_id"] == nil {
		t.Fatalf("budget inviato: %v", b)
	}
	bpath := "/api/v1/approvals/requests/" + b["approval_request_id"].(string) + "/withdraw"
	e.cur.do("POST", bpath, map[string]any{"reason": "x"}, http.StatusForbidden)
	e.fin.do("POST", bpath, map[string]any{"reason": "righe da rivedere"}, http.StatusNoContent)
	b = e.fin.do("GET", "/api/v1/finance/budgets/"+bid, nil, http.StatusOK)
	if b["status"] != "draft" || b["approval_status"] != "cancelled" || b["decision_note"] != "righe da rivedere" {
		t.Fatalf("budget ritirato: %v", b)
	}
	// La richiesta di partenza resta in Approvazione: il ritiro del budget non la tocca.
	if s := state(t, e.dm, key); s != "Approvazione" {
		t.Fatalf("il ritiro del budget ha spostato la richiesta in %q", s)
	}
	// Corretta, si rimanda e lo sponsor la approva.
	e.fin.do("POST", "/api/v1/finance/budgets/"+bid+"/submit", nil, http.StatusOK)
	decideFirst(t, e.sponsor, "Budget 2026 · v1")

	// Trasferimenti: un secondo budget approvato, un trasferimento sopra soglia (decide il PMO), ritirato.
	key2, _ := e.request("App mobile", 2_000_000)
	b2 := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key2, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 2_000_000}}}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b2["id"].(string)+"/submit", nil, http.StatusOK)
	decideFirst(t, e.sponsor, "Budget 2026 · v1")
	line := func(bid string) string {
		return e.fin.do("GET", "/api/v1/finance/budgets/"+bid, nil, http.StatusOK)["lines"].([]any)[0].(map[string]any)["id"].(string)
	}
	tr := e.fin.do("POST", "/api/v1/finance/transfers", map[string]any{"from_line_id": line(bid), "to_line_id": line(b2["id"].(string)),
		"amount_cents": 1_500_000, "reason": "Rinforzo"}, http.StatusCreated)
	if tr["status"] != "pending" || tr["approval_request_id"] == nil {
		t.Fatalf("trasferimento sopra soglia: %v", tr)
	}
	e.fin.do("POST", "/api/v1/approvals/requests/"+tr["approval_request_id"].(string)+"/withdraw", map[string]any{"reason": "importo sbagliato"}, http.StatusNoContent)
	for _, x := range e.fin.do("GET", "/api/v1/finance/transfers?fiscal_year_id="+fy, nil, http.StatusOK)["items"].([]any) {
		if m := x.(map[string]any); m["id"] == tr["id"] && m["status"] != "cancelled" {
			t.Fatalf("trasferimento ritirato: %v", m)
		}
	}
	// Il disponibile della riga di partenza torna intero.
	for _, l := range e.fin.do("GET", "/api/v1/finance/budgets/"+bid, nil, http.StatusOK)["lines"].([]any) {
		if m := l.(map[string]any); i64(m["pending_out_cents"]) != 0 || i64(m["effective_cents"]) != 3_000_000 {
			t.Fatalf("riga dopo il ritiro del trasferimento: %v", m)
		}
	}
}

// decideFirst approva il primo passo della posta di u con quell'etichetta.
func decideFirst(t *testing.T, u *user, stage string) {
	t.Helper()
	for _, it := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if m["stage"] == stage {
			u.do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
			return
		}
	}
	t.Fatalf("nessun passo %q nella posta", stage)
}

// Scadenza, sollecito ed escalation delle approvazioni ferme.
func TestApprovalsReminderAndDeadline(t *testing.T) {
	e := newOndataEnv(t, "solleciti")
	ctx := context.Background()
	// L'iter della fase Approvazione dà due giorni lavorativi per decidere.
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update approval_policies set rules = jsonb_set(rules, '{due_days}', '2') where stage = 'Approvazione'`)
		return err
	})
	key, id := e.request("Firma digitale", 4_000_000)
	budgetApprovato(t, id) // si chiede l'approvazione con il budget approvato
	e.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Approvazione"}, http.StatusOK)
	ar := e.approvals(e.dm, key)[0]
	due, _ := time.Parse(time.RFC3339, ar["due_at"].(string))
	if ar["due_at"] == nil || !due.After(time.Now().Add(48*time.Hour)) || ar["overdue"] != false {
		t.Fatalf("scadenza della decisione: %v", ar)
	}
	reqID := ar["id"].(string)
	path := "/api/v1/approvals/requests/" + reqID + "/remind"

	// Sollecito: chi l'ha chiesta sì, lo sponsor e un curioso no; una volta al giorno.
	e.cur.do("POST", path, nil, http.StatusForbidden)
	e.sponsor.do("POST", path, nil, http.StatusForbidden)
	if got := e.dm.do("POST", path, nil, http.StatusOK); got["to"] == nil {
		t.Fatalf("il sollecito dice a chi è andato: %v", got)
	}
	if got := e.pmo.do("POST", path, nil, http.StatusUnprocessableEntity); got["code"] != "validation.approval.reminded_recently" {
		t.Fatalf("secondo sollecito: %v", got)
	}
	if p := e.notices(e.sponsor)["approval/reminder"]; p == nil || p["stage"] != "Approvazione" {
		t.Fatalf("sollecito allo sponsor: %v", e.notices(e.sponsor))
	}
	if ar = e.approvals(e.dm, key)[0]; ar["reminded_at"] == nil {
		t.Fatalf("ultimo sollecito: %v", ar)
	}

	// Chi gestisce l'area delle approvazioni tramite la sua unità riceve l'escalation come chi la gestisce di persona.
	office := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Ufficio approvazioni", "kind": "department"}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/org/units/"+office+"/members/"+e.cur.member, map[string]any{"role": "member"}, http.StatusOK)
	e.admin.do("POST", "/api/v1/config-owners", map[string]any{"area": "approvals", "kind": "", "key": "", "holder_unit_id": office}, http.StatusCreated)

	// Prima della scadenza il job non fa nulla; dopo, un'escalation sola.
	check := func() int {
		var n int
		e.tx(func(tx pgx.Tx) error {
			var err error
			n, err = e.ap.CheckDeadlinesTenant(ctx, tx)
			return err
		})
		return n
	}
	if n := check(); n != 0 {
		t.Fatalf("escalation prima della scadenza: %d", n)
	}
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update approval_requests set due_at = now() - interval '1 hour' where id = $1`, reqID)
		return err
	})
	if n := check(); n != 1 {
		t.Fatalf("escalation dopo la scadenza: %d", n)
	}
	if n := check(); n != 0 {
		t.Fatalf("seconda escalation: %d", n)
	}
	if ar = e.approvals(e.dm, key)[0]; ar["overdue"] != true {
		t.Fatalf("approvazione scaduta: %v", ar)
	}
	if p := e.notices(e.sponsor)["approval/overdue"]; p == nil {
		t.Fatalf("avviso di scadenza allo sponsor: %v", e.notices(e.sponsor))
	}
	if p := e.notices(e.dm)["approval/escalation"]; p == nil || !strings.Contains(p["waiting"].(string), "Sponsor") && !strings.Contains(p["waiting"].(string), "sponsor") {
		t.Fatalf("escalation a chi l'ha chiesta: %v", e.notices(e.dm))
	}
	if p := e.notices(e.cur)["approval/escalation"]; p == nil {
		t.Fatalf("escalation a chi gestisce le approvazioni tramite l'unità: %v", e.notices(e.cur))
	}
}
