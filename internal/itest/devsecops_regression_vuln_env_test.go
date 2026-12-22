//go:build devtools

package itest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

const dsoVulnRegressionV = "/api/v1/devsecops/vuln"

// dsoVulnRegressionSide è un'organizzazione della prova: i suoi utenti per ruolo e il token della pipeline.
type dsoVulnRegressionSide struct {
	slug     string
	tenantID string
	users    map[string]*user
	pipeTok  string
	gateTok  string
}

// dsoVulnRegressionEnv: due organizzazioni sullo stesso server. La prima (A) ha dati di vulnerabilità,
// eccezioni, campagne, ricette, dichiarazioni e correzioni; la seconda (B) ha gli stessi ruoli e nessun dato.
type dsoVulnRegressionEnv struct {
	t    *testing.T
	d    *db.DB
	base string
	a, b *dsoVulnRegressionSide
	// ids: id di ogni vulnerabilità di A per identificativo CVE; data: la data fissa dell'orologio.
	ids   map[string]string
	today time.Time
	// excID: id delle due eccezioni in attesa di A («web» sulla vetrina, «ord» sugli ordini); riskKey: un rischio di A.
	excID    map[string]string
	riskKey  string
	campID   string
	manualID string
	recipeID string
	stmtID   string
	// apps: chiave del catalogo di ogni applicazione di A.
	apps map[string]string
}

// sub restituisce lo stesso ambiente con gli errori riferiti al sottotest.
func (e *dsoVulnRegressionEnv) sub(t *testing.T) *dsoVulnRegressionEnv {
	c := *e
	c.t = t
	return &c
}

// u restituisce l'utente di A con quel nome, legato al test corrente.
func (e *dsoVulnRegressionEnv) u(name string) *user { return e.side(e.a, name) }

// ub restituisce l'utente di B con quel nome.
func (e *dsoVulnRegressionEnv) ub(name string) *user { return e.side(e.b, name) }

func (e *dsoVulnRegressionEnv) side(s *dsoVulnRegressionSide, name string) *user {
	u, ok := s.users[name]
	if !ok {
		e.t.Fatalf("utente %q inesistente", name)
	}
	c := *u
	c.t = e.t
	return &c
}

// bearer: un client che si presenta con un token API.
func (e *dsoVulnRegressionEnv) bearer(token string) *user {
	return &user{t: e.t, base: e.base, c: &http.Client{Transport: bearerTransport(token)}}
}

// anon: un client senza sessione né token.
func (e *dsoVulnRegressionEnv) anon() *user { return anonClient(e.t, e.base) }

// snapshot è l'impronta dei dati di vulnerabilità, correzioni e configurazione di un'organizzazione: se non cambia,
// la richiesta rifiutata non ha toccato niente.
func (e *dsoVulnRegressionEnv) snapshot(s *dsoVulnRegressionSide) string {
	e.t.Helper()
	tables := []string{"findings", "vuln_events", "vuln_exceptions", "vuln_exception_findings", "vuln_campaigns", "vuln_recipes", "vuln_statements",
		"fix_attempts", "fix_attempt_changes", "fix_attempt_findings", "fix_attempt_decisions", "dependency_updates", "vuln_policy", "fix_policy",
		"renovate_policy", "renovate_proposals", "renovate_repo_configs", "approval_requests", "approval_steps", "approval_policies", "config_proposals"}
	var out []string
	for _, tb := range tables {
		var h string
		q := fmt.Sprintf(`select coalesce(md5(string_agg(to_jsonb(x)::text, '|' order by to_jsonb(x)::text)), '-') || ':' || count(*) from %s x where tenant_id = $1`, tb)
		if err := e.d.Owner.QueryRow(context.Background(), q, s.tenantID).Scan(&h); err != nil {
			e.t.Fatalf("impronta di %s: %v", tb, err)
		}
		out = append(out, tb+"="+h)
	}
	return strings.Join(out, "\n")
}

// unchanged lancia f e verifica che l'organizzazione indicata non sia cambiata.
func (e *dsoVulnRegressionEnv) unchanged(s *dsoVulnRegressionSide, f func()) {
	e.t.Helper()
	before := e.snapshot(s)
	f()
	if after := e.snapshot(s); after != before {
		e.t.Fatalf("la richiesta rifiutata ha cambiato i dati:\nprima:\n%s\ndopo:\n%s", before, after)
	}
}

// stage legge lo stadio di una vulnerabilità dal database.
func (e *dsoVulnRegressionEnv) stage(cve string) string {
	e.t.Helper()
	var s string
	if err := e.d.Owner.QueryRow(context.Background(), `select stage from findings where id = $1::uuid`, e.ids[cve]).Scan(&s); err != nil {
		e.t.Fatalf("stadio di %s: %v", cve, err)
	}
	return s
}

// count conta le righe di una tabella dell'organizzazione indicata.
func (e *dsoVulnRegressionEnv) count(s *dsoVulnRegressionSide, table, where string, args ...any) int {
	e.t.Helper()
	var n int
	q := fmt.Sprintf("select count(*) from %s where tenant_id = $1 %s", table, where)
	if err := e.d.Owner.QueryRow(context.Background(), q, append([]any{s.tenantID}, args...)...).Scan(&n); err != nil {
		e.t.Fatalf("conteggio di %s: %v", table, err)
	}
	return n
}

// itemsByCVE cerca per CVE tra le vulnerabilità visibili a chi legge.
func dsoVulnRegressionList(v any) []any { l, _ := v.([]any); return l }

func dsoVulnRegressionObj(v any) map[string]any { m, _ := v.(map[string]any); return m }

// newDsoVulnRegressionEnv prepara le due organizzazioni.
func newDsoVulnRegressionEnv(t *testing.T) *dsoVulnRegressionEnv {
	d := needDB(t)
	ctx := context.Background()
	stamp := strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	roles := map[string]string{"dm": "editor", "lead": "editor", "vlead": "editor", "lettore": "viewer", "sec": "security_ops", "cfg": "devsecops_admin"}
	e := &dsoVulnRegressionEnv{t: t, d: d, ids: map[string]string{}, excID: map[string]string{}, apps: map[string]string{}}
	e.today = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	sides := []*dsoVulnRegressionSide{{slug: "dva-" + stamp, users: map[string]*user{}}, {slug: "dvb-" + stamp, users: map[string]*user{}}}
	e.a, e.b = sides[0], sides[1]
	for _, s := range sides {
		ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: s.slug, Name: "Vulnerabilità " + s.slug, AdminEmail: "admin@" + s.slug + ".test", AdminPassword: testPassword, Provision: provision})
		if err != nil {
			t.Fatal(err)
		}
		s.tenantID = ten.TenantID
		for name, role := range roles {
			if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: s.slug, Email: name + "@" + s.slug + ".test", Name: name, Password: testPassword, Roles: []string{role}}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: s.slug, Email: "rm@" + s.slug + ".test", Name: "rm", Password: testPassword,
			Roles: []string{"risk_manager"}, Groups: []string{"Risk management"}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	var clock atomic.Int64
	clock.Store(e.today.Unix())
	now := func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	dso.Now, rk.Now = now, now
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(apiSrv.Close)
	e.base = srv.URL
	for _, s := range sides {
		for name := range roles {
			s.users[name] = login(t, srv.URL, name+"@"+s.slug+".test", testPassword)
		}
		s.users["rm"] = login(t, srv.URL, "rm@"+s.slug+".test", testPassword)
		s.users["admin"] = login(t, srv.URL, "admin@"+s.slug+".test", testPassword)
		s.pipeTok = s.users["admin"].do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
		s.gateTok = s.users["admin"].do("POST", "/api/v1/me/tokens", map[string]any{"name": "Gate", "scopes": []string{"devsecops.gate"}}, http.StatusCreated)["token"].(string)
	}
	e.seed()
	return e
}

// push manda alla pipeline di A un invio nel formato dei CI.
func (e *dsoVulnRegressionEnv) push(path string, body map[string]any) map[string]any {
	e.t.Helper()
	body["format"] = "regia.devsecops/v1"
	return bearerDo(e.t, e.base, e.a.pipeTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
}

func dsoVulnRegressionServices() (orders, web map[string]any) {
	return map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"},
		map[string]any{"name": "web-shop", "repository": "shop/web-shop", "application": "WEB"}
}

// seed popola A: catalogo, servizi in produzione, vulnerabilità, la politica delle eccezioni (approva `lead`),
// due eccezioni in attesa, una campagna, una ricetta, una dichiarazione e due correzioni.
func (e *dsoVulnRegressionEnv) seed() {
	t, V := e.t, dsoVulnRegressionV
	admin, dm, lead, vlead, sec := e.u("admin"), e.u("dm"), e.u("lead"), e.u("vlead"), e.u("sec")
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Vetrina", "lead_id": vlead.member}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n" +
		"WEB;Vetrina web;media;no;pubblici;Vetrina;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	for _, a := range dsoVulnRegressionList(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		o := dsoVulnRegressionObj(a)
		e.apps[o["code"].(string)] = o["key"].(string)
	}

	orders, web := dsoVulnRegressionServices()
	for _, svc := range []map[string]any{orders, web} {
		e.push("releases", map[string]any{"service": svc, "version": "1.0.0", "environment": "prod", "at": "2026-11-30T09:00:00Z"})
	}
	vuln := func(id, sev, pkg string) map[string]any {
		return map[string]any{"id": id, "severity": sev, "package": pkg, "version": "1.0.0", "fixed_in": "1.0.1", "layer": "app"}
	}
	report := func(svc map[string]any, vulns ...any) {
		e.push("vuln-reports", map[string]any{"service": svc, "version": "1.0.0", "scanner": "grype", "scanned_at": e.today.Format(time.RFC3339), "vulnerabilities": vulns})
	}
	report(orders, vuln("CVE-2026-90001", "critical", "minimatch"), vuln("CVE-2026-90002", "high", "express"),
		vuln("CVE-2026-90003", "medium", "moment"), vuln("CVE-2026-90005", "low", "debug"))
	report(web, vuln("CVE-2026-90004", "critical", "qs"), vuln("CVE-2026-90010", "medium", "react"),
		vuln("CVE-2026-90011", "medium", "nginx"), vuln("CVE-2026-90012", "medium", "lodash"), vuln("CVE-2026-90013", "medium", "zlib"))
	for _, c := range []string{"90001", "90002", "90003", "90004", "90005", "90010", "90011", "90012", "90013"} {
		cve := "CVE-2026-" + c
		items := dsoVulnRegressionList(sec.do("GET", V+"/items?stage=all&q="+cve, nil, http.StatusOK)["items"])
		if len(items) != 1 {
			t.Fatalf("vulnerabilità %s: attesa una, trovate %d", cve, len(items))
		}
		e.ids[cve] = dsoVulnRegressionObj(items[0])["id"].(string)
	}

	until := e.today.AddDate(0, 0, 30).Format(time.DateOnly)
	rules := []any{map[string]any{"when": map[string]any{"risk_lte": 4}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"member": lead.member}}}}}}
	admin.do("PUT", V+"/config/exception-policy", map[string]any{"rules": rules}, http.StatusOK)
	e.riskKey = e.u("rm").do("POST", "/api/v1/risks", map[string]any{"title": "Dipendenza vulnerabile", "category": "Terze parti", "inherent_likelihood": 3, "inherent_impact": 3}, http.StatusCreated)["key"].(string)
	for name, cve := range map[string]string{"web": "CVE-2026-90010", "ord": "CVE-2026-90003"} {
		r := dm.do("POST", V+"/exceptions", map[string]any{"ids": []string{e.ids[cve]}, "reason": "Componente non raggiungibile", "until": until}, http.StatusCreated)
		e.excID[name] = dsoVulnRegressionObj(dsoVulnRegressionList(r["items"])[0])["id"].(string)
	}

	e.stmtID = vlead.do("POST", V+"/statements", map[string]any{"cve": "CVE-2026-90012", "application": e.apps["WEB"], "status": "not_affected",
		"justification": "vulnerable_code_not_in_execute_path", "note": "Il percorso non viene eseguito", "until": until}, http.StatusCreated)["statement"].(map[string]any)["id"].(string)
	// La CVE 90012 è ora «non ci riguarda»: la dichiarazione serve alla revoca. Il rilievo 90001 resta per la campagna.
	camp := sec.do("POST", V+"/campaigns", map[string]any{"cve": "CVE-2026-90001", "title": "minimatch ovunque",
		"recipe": map[string]any{"package": "minimatch", "safe_version": "3.1.2", "strategy": "direct"}}, http.StatusCreated)
	e.campID = camp["id"].(string)
	e.recipeID = dsoVulnRegressionObj(camp["recipe"])["id"].(string)

	e.manualID = sec.do("POST", V+"/manual", map[string]any{"application": e.apps["ORD"], "kind": "pentest", "title": "Sessione senza scadenza", "severity": "high",
		"reference": "PT-2026-01"}, http.StatusCreated)["id"].(string)

	e.push("fix-attempts", map[string]any{"service": orders, "ref": "fix/express", "base_version": "1.0.0", "version": "1.0.1", "status": "ready", "engine": "correttore",
		"changes":  []any{map[string]any{"package": "express", "from": "4.19.2", "to": "4.21.0", "strategy": "override", "parent": "body-parser"}},
		"checks":   []any{map[string]any{"name": "test", "before": "passed", "after": "failed"}},
		"tests":    map[string]any{"before": 120, "after": 110},
		"coverage": map[string]any{"before": 80, "after": 70}, "fixed": []any{"CVE-2026-90002"}})
	e.push("fix-attempts", map[string]any{"service": orders, "ref": "fix/moment", "base_version": "1.0.0", "version": "1.0.2", "status": "ready", "engine": "correttore",
		"changes": []any{map[string]any{"package": "moment", "from": "1.0.0", "to": "1.0.1", "strategy": "direct"}},
		"checks":  []any{map[string]any{"name": "test", "before": "passed", "after": "passed"}}, "tests": map[string]any{"before": 120, "after": 120}})
}

// dsoVulnRegressionStatus lancia la richiesta senza fallire e restituisce lo stato.
func dsoVulnRegressionStatus(u *user, method, path string, body any) int {
	u.t.Helper()
	return u.doRaw(method, path, body).status
}

// need fallisce se lo stato ricevuto non è quello atteso.
func (e *dsoVulnRegressionEnv) need(u *user, method, path string, body any, want int) {
	e.t.Helper()
	if got := dsoVulnRegressionStatus(u, method, path, body); got != want {
		e.t.Fatalf("%s %s: stato %d, atteso %d", method, path, got, want)
	}
}

// rowID restituisce l'id (testo) della prima riga di A che soddisfa la condizione.
func (e *dsoVulnRegressionEnv) rowID(table, where string, args ...any) string {
	e.t.Helper()
	var id string
	q := fmt.Sprintf("select id::text from %s where tenant_id = $1 and %s order by 1 limit 1", table, where)
	if err := e.d.Owner.QueryRow(context.Background(), q, append([]any{e.a.tenantID}, args...)...).Scan(&id); err != nil {
		e.t.Fatalf("id da %s: %v", table, err)
	}
	return id
}
