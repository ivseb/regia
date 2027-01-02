//go:build devtools

// Ambiente e aiuti per le prove del budget.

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
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

func (e *budgetEnv) eventi(u *user, event string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, it := range u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if p, _ := m["payload"].(map[string]any); m["kind"] == "budget" && p["event"] == event {
			out = append(out, p)
		}
	}
	return out
}

// approvaBudget crea, invia e fa approvare dallo sponsor un budget senza area (la richiesta non ha un'unità).
func (e *budgetEnv) approvaBudget(title, cat string, amount int64) string {
	e.t.Helper()
	key, _ := e.request(title)
	b := e.newBudget(key, cat, amount, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
	return key
}

// forwardUntilPrioritization porta la richiesta in Prioritizzazione, da dove si chiede l'approvazione.
func (e *budgetEnv) forwardUntilPrioritization(id string) {
	e.t.Helper()
	for _, to := range []string{"Inviata", "Triage", "Valutazione"} {
		e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	e.admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_low_cents": 8_000_000, "estimate_high_cents": 12_000_000, "estimate_effort_days": 140}, http.StatusNoContent)
	e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Prioritizzazione"}, http.StatusOK)
}

// requestWithUnit crea una richiesta e le assegna l'unità richiedente (vuota = nessuna).
func (e *budgetEnv) requestWithUnit(title, unit string) (key, id string) {
	e.t.Helper()
	key, id = e.request(title)
	if unit != "" {
		if _, err := e.d.Owner.Exec(context.Background(), `update ext_demand set requesting_unit_id = $2 where element_id = $1`, id, unit); err != nil {
			e.t.Fatal(err)
		}
	}
	return key, id
}

// returnPair crea una richiesta e un progetto collegati, con la richiesta «In esecuzione» e uno stanziamento
// di 30.000 € per il progetto sotto Sviluppo. Restituisce chiavi e id.
func (e *budgetEnv) returnPair(title string, period, devNode string) (reqKey, reqID, prjKey, prjID, alloc string) {
	e.t.Helper()
	reqKey, reqID = e.request(title)
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto " + title, "template": "mixed"}, http.StatusCreated)
	prjKey, prjID = p["key"].(string), p["id"].(string)
	ctx := context.Background()
	if _, err := e.d.Owner.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, e.tenantID, prjID, reqID); err != nil {
		e.t.Fatal(err)
	}
	// La richiesta è già in esecuzione (si salta la catena di approvazioni, che qui non è in prova).
	if _, err := e.d.Owner.Exec(ctx, `update elements e set state_id = o.id from element_types t, options o
		where e.id = $1 and t.id = e.type_id and t.tenant_id = e.tenant_id and o.tenant_id = e.tenant_id and o.option_set_id = t.state_set_id and o.name = 'In esecuzione'`, reqID); err != nil {
		e.t.Fatal(err)
	}
	if got := e.statusOf(reqKey); got != "In esecuzione" {
		e.t.Fatalf("stato della richiesta: %q", got)
	}
	alloc = e.alloc(e.dev, period, devNode, map[string]any{"element_id": prjID, "amount_cents": 3_000_000}, http.StatusCreated)["id"].(string)
	return
}

// approveTransfersAbove: sopra l'importo gli spostamenti tra aree li decide il comitato investimenti.
func (e *budgetEnv) approveTransfersAbove(cents int64) {
	e.t.Helper()
	e.fin.do("PUT", "/api/v1/budget/settings", map[string]any{"transfer_threshold_cents": cents, "transfer_body_kind": "investment_committee"}, http.StatusOK)
}

// decideInbox decide il primo passo in attesa il cui stage è quello indicato.
func (e *budgetEnv) decideInbox(u *user, stage, decision string) {
	e.t.Helper()
	for _, it := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if m["stage"] == stage {
			u.do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": decision, "comment": "ok"}, http.StatusNoContent)
			return
		}
	}
	e.t.Fatalf("nessun passo %q nella posta di %s", stage, u.member)
}

// smallExercise crea l'esercizio 2026 con plafond 10.000 € (un solo passo di approvazione) e ne restituisce il periodo.
func (e *budgetEnv) smallExercise() string {
	e.t.Helper()
	e.fy = e.fiscalYear("2026", "2026-01-01", "2026-12-31", 1_000_000)
	return e.periods(e.fy)[0]["id"].(string)
}

// budgetApprovedByChain crea, invia e fa approvare dallo sponsor un budget di 10.000 € (un solo passo).
func (e *budgetEnv) budgetApprovedByChain(key string, cat string) {
	e.t.Helper()
	b := e.newBudget(key, cat, 1_000_000, nil)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
}

func (e *budgetEnv) newBudget(key, cat string, amount int64, extra map[string]any) map[string]any {
	e.t.Helper()
	body := map[string]any{"element": key, "fiscal_year_id": e.fy, "lines": []map[string]any{{"cost_category_id": cat, "amount_cents": amount}}}
	for k, v := range extra {
		body[k] = v
	}
	return e.fin.do("POST", "/api/v1/finance/budgets", body, http.StatusCreated)
}

// openPeriods apre i periodi in pianificazione (gli esercizi futuri nascono in pianificazione).
func (e *budgetEnv) openPeriods(ps []map[string]any) {
	e.t.Helper()
	for _, p := range ps {
		if p["status"] == "planning" {
			e.fin.do("POST", "/api/v1/budget/periods/"+p["id"].(string)+"/open", nil, http.StatusOK)
		}
	}
}

func (e *budgetEnv) approvalMode(mode string) {
	e.t.Helper()
	got := e.fin.do("PUT", "/api/v1/budget/settings", map[string]any{"approval_mode": mode}, http.StatusOK)
	if got["approval_mode"] != mode {
		e.t.Fatalf("modalità non salvata: %v", got)
	}
}

func (e *budgetEnv) opzioni(budgetID string) map[string]any {
	e.t.Helper()
	return e.fin.do("GET", "/api/v1/budget/element-allocations?budget_id="+budgetID, nil, http.StatusOK)
}

func (e *budgetEnv) speso(elementID string, cents int64) {
	e.t.Helper()
	if _, err := e.d.Owner.Exec(context.Background(), `insert into cost_rollups (tenant_id, element_id, period, cost_category_id, kind, amount_base_cents)
		values ($1, $2, '2026-03-01', $3, 'actual', $4)`, e.tenantID, elementID, e.categories()["PERS"], cents); err != nil {
		e.t.Fatal(err)
	}
}

type budgetEnv struct {
	t        *testing.T
	d        *db.DB
	slug     string
	tenantID string
	url      string
	// persone: finanza, amministratore, responsabile dell'area IT, di Sviluppo e di Infrastruttura,
	// responsabile di Marketing, PM di un progetto, sponsor, un membro del team senza ruoli di budget.
	admin, fin, area, dev, infra, mk, pm, sponsor, team *user
	// unità
	it, dsv, dinf, marketing string
	fy                       string
}

func (e *budgetEnv) categories() map[string]string {
	cats := map[string]string{}
	for _, c := range e.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	return cats
}

// approvalRequest restituisce la richiesta di approvazione di processo della richiesta (non quella del budget).
func (e *budgetEnv) approvalRequest(key string) map[string]any {
	e.t.Helper()
	for _, a := range e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"].([]any) {
		if m := a.(map[string]any); m["subject"] == "stage_gate" {
			return m
		}
	}
	return nil
}

// allocated restituisce lo stanziato del primo nodo del periodo la cui etichetta contiene label (-1 se manca).
func (e *budgetEnv) allocated(period, label string) int64 {
	for _, n := range e.fin.do("GET", "/api/v1/budget/tree?period_id="+period, nil, http.StatusOK)["items"].([]any) {
		if m := n.(map[string]any); strings.Contains(m["label"].(string), label) {
			return i64(m["allocated_cents"])
		}
	}
	return -1
}

// budgetSubmitted crea e invia da u il budget di una richiesta nuova, con lo sponsor indicato; restituisce la chiave, il
// budget e il passo in attesa come lo vede u.
func (e *budgetEnv) budgetSubmitted(u *user, titolo, sponsor string) (key, budget string) {
	e.t.Helper()
	r := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": titolo, "sponsor_id": sponsor}, http.StatusCreated)
	key = r["key"].(string)
	b := u.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": e.fy,
		"lines": []map[string]any{{"cost_category_id": e.categories()["CONS"], "amount_cents": 1_000_000}}}, http.StatusCreated)
	budget = b["id"].(string)
	u.do("POST", "/api/v1/finance/budgets/"+budget+"/submit", nil, http.StatusOK)
	return key, budget
}

func (e *budgetEnv) statusOf(key string) string {
	e.t.Helper()
	return e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)["state"].(string)
}

func newBudgetEnv(t *testing.T, prefix string) *budgetEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Budget " + prefix, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, portfolio.Provision, finance.Provision, projects.Provision},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ email, roles string }{
		{"fin", "editor,finance"}, {"area", "viewer"}, {"dev", "viewer"}, {"infra", "viewer"}, {"mk", "viewer"},
		{"pm", "editor"}, {"sponsor", "viewer"}, {"team", "editor"},
	} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: m.email + "@" + slug + ".test", Name: m.email,
			Password: testPassword, Roles: strings.Split(m.roles, ",")}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &budgetEnv{t: t, d: d, slug: slug, tenantID: ten.TenantID, url: srv.URL}
	l := func(n string) *user { return login(t, srv.URL, n+"@"+slug+".test", testPassword) }
	e.admin, e.fin, e.area, e.dev, e.infra, e.mk = l("admin"), l("fin"), l("area"), l("dev"), l("infra"), l("mk")
	e.pm, e.sponsor, e.team = l("pm"), l("sponsor"), l("team")

	// Organizzazione: Direzione IT (area) con Sviluppo e Infrastruttura; Marketing a parte.
	unit := func(name, code, kind, parent, manager string) string {
		body := map[string]any{"name": name, "code": code, "kind": kind}
		if parent != "" {
			body["parent_id"] = parent
		}
		if manager != "" {
			body["manager_id"] = manager
		}
		return e.admin.do("POST", "/api/v1/org/units", body, http.StatusCreated)["id"].(string)
	}
	e.it = unit("Direzione IT", "IT", "division", "", e.area.member)
	e.dsv = unit("Sviluppo", "IT-DEV", "department", e.it, e.dev.member)
	e.dinf = unit("Infrastruttura", "IT-INF", "department", e.it, e.infra.member)
	e.marketing = unit("Marketing", "MKT", "division", "", e.mk.member)
	return e
}

func (e *budgetEnv) stepsWithoutDecisions(req map[string]any, versione string) {
	e.t.Helper()
	steps := req["steps"].([]any)
	if len(steps) == 0 {
		e.t.Fatalf("la richiesta ha dei passi: %v", req)
	}
	for _, s := range steps {
		m := s.(map[string]any)
		if m["decision"] != "skipped" || !strings.Contains(m["comment"].(string), "Approvata insieme al budget 2026 · "+versione+" il ") {
			e.t.Fatalf("il passo dice perché non serve: %v", m)
		}
	}
}

// requestPolicy riscrive l'approvazione della richiesta con un'unica regola per tutti, con i passi indicati.
func (e *budgetEnv) requestPolicy(passi ...map[string]any) {
	e.t.Helper()
	e.requestRules(map[string]any{"when": map[string]any{}, "steps": passi})
}

// requestRules sostituisce le regole dell'approvazione della richiesta.
func (e *budgetEnv) requestRules(rules ...map[string]any) {
	e.t.Helper()
	items := e.admin.do("GET", "/api/v1/approval-policies?process=demand_standard", nil, http.StatusOK)["items"].([]any)
	if len(items) != 1 {
		e.t.Fatalf("politica dell'approvazione della richiesta: %v", items)
	}
	url := "/api/v1/approval-policies/" + items[0].(map[string]any)["id"].(string)
	det := e.admin.do("GET", url, nil, http.StatusOK)
	e.admin.do("PUT", url, map[string]any{"version": det["version"], "rules": map[string]any{"outcomes": det["rules"].(map[string]any)["outcomes"], "rules": rules}}, http.StatusOK)
}

// decideCommittee approva il passo ancora in attesa della richiesta (il comitato), d'ufficio come amministratore.
func (e *budgetEnv) decideCommittee(key string) {
	e.t.Helper()
	for _, st := range e.approvalRequest(key)["steps"].([]any) {
		if m := st.(map[string]any); m["decision"] == "pending" {
			e.admin.do("POST", "/api/v1/approvals/steps/"+m["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "Deciso dal comitato"}, http.StatusNoContent)
			return
		}
	}
	e.t.Fatal("nessun passo in attesa")
}

// auditConteggio conta le voci del registro con l'azione indicata.
func (e *budgetEnv) auditConteggio(action string) int {
	e.t.Helper()
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2`, e.tenantID, action).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// asTx esegue fn in una transazione del tenant con il profilo indicato (membro e, se serve, finanza).
func (e *budgetEnv) asTx(member string, finance bool, fn func(tx pgx.Tx)) {
	e.t.Helper()
	if err := e.d.InTenant(context.Background(), e.tenantID, db.TenantOpts{Member: member, Finance: finance}, func(tx pgx.Tx) error {
		fn(tx)
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
}

// partialHistory cerca nella cronologia dell'elemento la nota «coperta in parte» e la restituisce.
func (e *budgetEnv) partialHistory(key string) map[string]any {
	e.t.Helper()
	for _, a := range e.admin.do("GET", "/api/v1/elements/"+key+"/activity", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		if m["field_key"] == "together_partial" {
			added, _ := m["added"].(map[string]any)
			return added
		}
	}
	return nil
}

// fiscalYear crea un esercizio con plafond e restituisce il suo id.
func (e *budgetEnv) fiscalYear(name, start, end string, envelope int64) string {
	return e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": name, "start_date": start, "end_date": end,
		"envelope_cents": envelope}, http.StatusCreated)["id"].(string)
}

func (e *budgetEnv) periods(fy string) []map[string]any {
	e.t.Helper()
	var out []map[string]any
	for _, p := range e.fin.do("GET", "/api/v1/budget/periods?fiscal_year_id="+fy, nil, http.StatusOK)["items"].([]any) {
		out = append(out, p.(map[string]any))
	}
	return out
}

// tree restituisce i nodi del periodo come li vede l'utente, per etichetta.
func (e *budgetEnv) tree(u *user, period string) map[string]map[string]any {
	e.t.Helper()
	out := map[string]map[string]any{}
	for _, n := range u.do("GET", "/api/v1/budget/tree?period_id="+period, nil, http.StatusOK)["items"].([]any) {
		m := n.(map[string]any)
		out[m["label"].(string)] = m
		if m["kind"] == "element" { // anche per titolo, senza la chiave («DEM-1 Titolo»)
			_, title, _ := strings.Cut(m["label"].(string), " ")
			out[title] = m
		}
	}
	return out
}

func (e *budgetEnv) alloc(u *user, period, parent string, body map[string]any, want int) map[string]any {
	e.t.Helper()
	body["period_id"], body["parent_id"] = period, parent
	return u.do("POST", "/api/v1/budget/allocations", body, want)
}

// Un albero base: plafond 1.000.000 → IT 400.000 (Sviluppo 150.000, Infrastruttura 100.000), Marketing 200.000.
func (e *budgetEnv) baseTree() (period string, ids map[string]string) {
	e.t.Helper()
	fy := e.fiscalYear("2026", "2026-01-01", "2026-12-31", 100_000_000)
	ps := e.periods(fy)
	if len(ps) != 1 {
		e.t.Fatalf("periodi: %v", ps)
	}
	e.fy = fy
	period = ps[0]["id"].(string)
	root := ps[0]["root_id"].(string)
	ids = map[string]string{"root": root}
	ids["it"] = e.alloc(e.fin, period, root, map[string]any{"org_unit_id": e.it, "amount_cents": 40_000_000}, http.StatusCreated)["id"].(string)
	ids["mkt"] = e.alloc(e.fin, period, root, map[string]any{"org_unit_id": e.marketing, "amount_cents": 20_000_000}, http.StatusCreated)["id"].(string)
	ids["dev"] = e.alloc(e.area, period, ids["it"], map[string]any{"org_unit_id": e.dsv, "amount_cents": 15_000_000}, http.StatusCreated)["id"].(string)
	ids["inf"] = e.alloc(e.area, period, ids["it"], map[string]any{"org_unit_id": e.dinf, "amount_cents": 10_000_000}, http.StatusCreated)["id"].(string)
	return period, ids
}

func (e *budgetEnv) request(title string) (key, id string) {
	e.t.Helper()
	r := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": e.sponsor.member}, http.StatusCreated)
	return r["key"].(string), r["id"].(string)
}
