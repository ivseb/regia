//go:build devtools

// Ambienti di prova con organizzazione, persone e ruoli pronti, usati da più aree.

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
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/finance"
	"regia/internal/modules/grc"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// tracEnv: test e accettazione del business: un progetto con la sua referente di business (solo
// il ruolo «Richiedente»), il responsabile dei test, un tester, il PM e un estraneo.
type tracEnv struct {
	t                                     *testing.T
	slug                                  string
	tenantID                              string
	admin, qa, tester, pm, ref, ref2, apr *user
	url                                   string
}

func newTracEnv(t *testing.T) *tracEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	eng := engine.New()
	ap := approval.Register(eng)
	rq := requirements.Register(eng, ap)
	kb := knowledge.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Requirements: rq, Devsecops: devsecops.Register(eng, rq), GRC: grc.Register(eng), Knowledge: kb,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	slug := strings.ReplaceAll("acc-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Accettazione", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, reviews.Provision, requirements.Provision, work.Provision,
			grc.Provision, projects.Provision, knowledge.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	e := &tracEnv{t: t, slug: slug, tenantID: ten.TenantID, url: srv.URL, admin: login(t, srv.URL, "admin@"+slug+".test", testPassword)}
	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": true}}, http.StatusOK)
	for name, roles := range map[string][]string{"qa": {"test_manager"}, "tester": {"tester"}, "pm": {"viewer"}, "ref": {"requester"}, "ref2": {"viewer"}, "apr": {"editor"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	l := func(n string) *user { return login(t, srv.URL, n+"@"+slug+".test", testPassword) }
	e.qa, e.tester, e.pm, e.ref, e.ref2, e.apr = l("qa"), l("tester"), l("pm"), l("ref"), l("ref2"), l("apr")
	return e
}

// ondata2Env è l'ambiente comune dei test dell'AI: un tenant con un amministratore, un
// editor e un richiedente del portale, il server API e l'accesso al database.
type ondata2Env struct {
	d              *db.DB
	srv            *httptest.Server
	slug, tid      string
	admin, ed, cur *user
	ctx            context.Context
	obj            func(any) map[string]any
	list           func(any) []any
	// api è il server, per i lavori in background (wiki personale).
	api *api.Server
}

func newOndata2(t *testing.T, prefix string) *ondata2Env {
	d := needDB(t)
	ctx := context.Background()
	stamp := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	slug := prefix + "-" + stamp
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "AI " + slug, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision}}); err != nil {
		t.Fatal(err)
	}
	for n, in := range map[string]tenant.MemberInput{
		"ed":      {Roles: []string{"editor"}},
		"curioso": {MemberType: "requester", Roles: []string{"requester"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, n+"@"+slug+".test", n, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	wk := work.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Work: wk,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(srv.Close)
	e := &ondata2Env{d: d, srv: srv, slug: slug, ctx: ctx, api: apiSrv,
		obj:  func(v any) map[string]any { m, _ := v.(map[string]any); return m },
		list: func(v any) []any { l, _ := v.([]any); return l }}
	if err := d.Owner.QueryRow(ctx, `select id::text from tenants where slug = $1`, slug).Scan(&e.tid); err != nil {
		t.Fatal(err)
	}
	e.admin = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	e.ed = login(t, srv.URL, "ed@"+slug+".test", testPassword)
	e.cur = login(t, srv.URL, "curioso@"+slug+".test", testPassword)
	return e
}

func (e *ondata2Env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.d.InTenant(e.ctx, e.tid, db.TenantOpts{}, func(tx pgx.Tx) error {
		return tx.QueryRow(e.ctx, sql, args...).Scan(&n)
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *ondata2Env) mcpSession(t *testing.T, token string) *mcp.ClientSession {
	t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := c.Connect(e.ctx, &mcp.StreamableClientTransport{Endpoint: e.srv.URL + api.MCPPath,
		HTTPClient: &http.Client{Transport: bearerRT{token}}, DisableStandaloneSSE: true, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatalf("connessione MCP: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// approveAll fa decidere a sponsor e PMO tutti i passi aperti della richiesta di approvazione più recente.
func (e *ondataEnv) approveAll(key string) {
	e.t.Helper()
	for range 3 {
		for _, u := range []*user{e.sponsor, e.pmo} {
			for _, s := range e.approvals(u, key)[0]["steps"].([]any) {
				st := s.(map[string]any)
				if st["can_decide"] == true {
					u.do("POST", "/api/v1/approvals/steps/"+st["id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
				}
			}
		}
	}
}

// aggiungi crea un membro con i ruoli dati nell'organizzazione dell'ambiente e lo fa entrare.
func (e *ondataEnv) aggiungi(name string, roles ...string) *user {
	e.t.Helper()
	var slug string
	if err := e.d.Owner.QueryRow(context.Background(), `select slug from tenants where id = $1`, e.tenantID).Scan(&slug); err != nil {
		e.t.Fatal(err)
	}
	if _, err := tenant.AddMember(context.Background(), e.d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
		e.t.Fatal(err)
	}
	return login(e.t, e.dm.base, name+"@"+slug+".test", testPassword)
}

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

// Responsabili della configurazione (docs/development/config-owners.md): chi ha solo
// element.read ma è responsabile di un processo, di un team valutatore, di un catalogo dei
// requisiti, di un iter di approvazione o di un'area configura quello che gli spetta e niente
// altro; la revoca toglie l'accesso; chi amministra continua a poter fare tutto.
type respEnv struct {
	t    *testing.T
	base string
	slug string
	adm  *user
	ids  map[string]string
}

func newRespEnv(t *testing.T, members map[string]tenant.MemberInput) *respEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("resp-"+time.Now().Format("150405.000000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Responsabili", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, finance.Provision}}); err != nil {
		t.Fatal(err)
	}
	e := &respEnv{t: t, slug: slug, ids: map[string]string{}}
	for name, in := range members {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		id, err := tenant.AddMember(ctx, d, in)
		if err != nil {
			t.Fatal(err)
		}
		e.ids[name] = id
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	t.Cleanup(srv.Close)
	e.base = srv.URL
	e.adm = e.as("admin")
	return e
}

func (e *respEnv) as(name string) *user {
	return login(e.t, e.base, name+"@"+e.slug+".test", testPassword)
}

func (e *respEnv) countAudit(action string) int {
	e.t.Helper()
	var n int
	if err := needDB(e.t).Owner.QueryRow(context.Background(), `select count(*) from audit_log l join tenants t on t.id = l.tenant_id where t.slug = $1 and l.action = $2`, e.slug, action).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// assign assegna un responsabile (persona o gruppo) e restituisce l'id dell'assegnazione.
func (e *respEnv) assign(area, kind, key string, who map[string]any) string {
	e.t.Helper()
	body := map[string]any{"area": area, "kind": kind, "key": key}
	for k, v := range who {
		body[k] = v
	}
	return e.adm.do("POST", "/api/v1/config-owners", body, http.StatusCreated)["id"].(string)
}

func (e *respEnv) revoke(id string) {
	e.t.Helper()
	e.adm.do("DELETE", "/api/v1/config-owners/"+id, nil, http.StatusNoContent)
}

func (e *respEnv) group(name string, members ...string) string {
	e.t.Helper()
	g := e.adm.do("POST", "/api/v1/admin/groups", map[string]any{"name": name}, http.StatusCreated)["id"].(string)
	for _, m := range members {
		e.adm.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]any{"member_id": e.ids[m]}, http.StatusNoContent)
	}
	return g
}

// viewers prepara i membri di prova: «nome» ha solo il ruolo viewer (element.read), «name:ruolo» un altro ruolo.
func viewers(names ...string) map[string]tenant.MemberInput {
	out := map[string]tenant.MemberInput{}
	for _, n := range names {
		name, role, _ := strings.Cut(n, ":")
		if role == "" {
			role = "viewer"
		}
		out[name] = tenant.MemberInput{Roles: []string{role}}
	}
	return out
}

// auditCount conta gli eventi del registro dell'organizzazione con quell'azione.
func auditCount(t *testing.T, e *ondataEnv, action string) int {
	t.Helper()
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2`, e.tenantID, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
