//go:build devtools

// Ambienti e aiuti per le prove delle richieste, delle campagne e del passaggio al progetto.

package itest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/devtools/fakeai"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/demandproject"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

type campEnv struct {
	e                *sgEnv
	admin, dm, req   *user
	fy               string
	alfa, beta       string // identificativi delle opzioni del campo del gruppo
	keys             map[string]string
	ids              map[string]string
	camp             string
	svc              *demand.Campaigns
	exec             func(q string, args ...any)
	today, yesterday string
}

func newCampEnv(t *testing.T) *campEnv {
	e := newSGEnv(t, "camp")
	c := &campEnv{e: e, keys: map[string]string{}, ids: map[string]string{}}
	c.admin = login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	c.dm = e.member("demandmanager", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	c.req = e.member("richiedente", tenant.MemberInput{Roles: []string{"requester"}})
	c.svc = demand.NewCampaigns(nil, nil, nil)
	now := time.Now().UTC()
	c.today, c.yesterday = now.Format("2006-01-02"), now.AddDate(0, 0, -1).Format("2006-01-02")
	c.exec = func(q string, args ...any) {
		t.Helper()
		if _, err := testDB.Owner.Exec(context.Background(), q, append([]any{e.tenantID}, args...)...); err != nil {
			t.Fatalf("%v: %s", err, q)
		}
	}
	// Il campo del gruppo, a scelta tra due programmi.
	f := c.admin.do("POST", "/api/v1/fields", map[string]any{"key": "programma_demand", "name": "Programma", "data_type": "enum",
		"options": []map[string]any{{"name": "Alfa"}, {"name": "Beta"}}}, http.StatusCreated)
	for _, o := range f["options"].([]any) {
		m := o.(map[string]any)
		if m["name"] == "Alfa" {
			c.alfa = m["id"].(string)
		} else {
			c.beta = m["id"].(string)
		}
	}
	c.admin.do("PUT", "/api/v1/fields/programma_demand/types/business_request", map[string]any{}, http.StatusOK)
	// L'esercizio 2027 con un plafond da 1.000 € (100.000 centesimi).
	if err := testDB.Owner.QueryRow(context.Background(), `insert into fiscal_years (tenant_id, name, start_date, end_date, envelope_cents)
		values ($1, '2027', '2027-01-01', '2027-12-31', 100000) returning id::text`, e.tenantID).Scan(&c.fy); err != nil {
		t.Fatal(err)
	}
	return c
}

// request crea una richiesta (fuori dalla Bozza, così entra in graduatoria) con stima e programma.
func (c *campEnv) request(name, group string, estimate int64) {
	body := map[string]any{"title": name, "fields": map[string]any{"programma_demand": group}}
	if estimate > 0 {
		body["estimate_low_cents"], body["estimate_high_cents"] = estimate, estimate
	}
	r := c.dm.do("POST", "/api/v1/demand/requests", body, http.StatusCreated)
	c.dm.do("POST", "/api/v1/elements/"+r["id"].(string)+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	c.keys[name], c.ids[name] = r["key"].(string), r["id"].(string)
}

func (c *campEnv) census() map[string]any {
	return c.admin.do("GET", "/api/v1/demand/campaigns/"+c.camp+"/census", nil, http.StatusOK)
}

func (c *campEnv) auditN(t *testing.T, action string) int {
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2`, c.e.tenantID, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// reapply applica di nuovo il modello «Dal demand al progetto» all'organizzazione di prova.
func (e *dpEnv) reapply() {
	e.t.Helper()
	ctx := context.Background()
	if err := tenant.Apply(ctx, needDB(e.t), e.slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModelFull(ctx, tx, adminID, demandproject.ModelKey)
		return err
	}); err != nil {
		e.t.Fatalf("riapplicazione del modello: %v", err)
	}
}

// dpEnv è un'organizzazione nuova con il modello «Dal demand al progetto» già applicato e qualche persona.
type dpEnv struct {
	t     *testing.T
	slug  string
	tenID string
	srv   *httptest.Server
	users map[string]*user
}

func newDpEnv(t *testing.T, prefix string, before ...string) *dpEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Dal demand al progetto", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range append(before, demandproject.ModelKey) {
		if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
			_, err := api.ApplyModelFull(ctx, tx, adminID, key)
			return err
		}); err != nil {
			t.Fatalf("modello %s: %v", key, err)
		}
	}
	names := []string{"sponsor", "membro", "estraneo", "lead", "pmo"}
	for _, n := range names {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: n + "@" + slug + ".test", Name: strings.ToUpper(n[:1]) + n[1:],
			Password: testPassword, Roles: []string{"editor"}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	t.Cleanup(srv.Close)
	e := &dpEnv{t: t, slug: slug, tenID: ten.TenantID, srv: srv, users: map[string]*user{}}
	for _, n := range append([]string{"admin"}, names...) {
		e.users[n] = login(t, srv.URL, n+"@"+slug+".test", testPassword)
	}
	return e
}

// demandRegressionEnableAI accende l'AI con il fornitore finto nell'organizzazione e le dà un catalogo con una sola applicazione.
func demandRegressionEnableAI(t *testing.T, o *demandRegressionOrg) {
	t.Helper()
	if demandRegressionAIReady[o.tenantID] {
		return
	}
	admin := o.u("admin")
	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelDeep}}, http.StatusOK)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{
		"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nCRM;Anagrafica clienti CRM;media;no;personali;Dati;\n"}, http.StatusOK)
	demandRegressionAIProvider[o.tenantID] = fake["id"]
	demandRegressionAIReady[o.tenantID] = true
}

var demandRegressionCounter int

func demandRegressionName(prefix string) string {
	demandRegressionCounter++
	return fmt.Sprintf("%s %d", prefix, demandRegressionCounter)
}

// demandRegressionNewRequest apre una richiesta come la persona indicata e restituisce chiave e identificativo.
func demandRegressionNewRequest(o *demandRegressionOrg, who, title string) (key, id string) {
	r := o.u(who).do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)
	return r["key"].(string), r["id"].(string)
}

func demandRegressionMove(o *demandRegressionOrg, who, id string, to ...string) {
	for _, s := range to {
		o.u(who).do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": s, "comment": "passaggio della prova"}, http.StatusOK)
	}
}

func demandRegressionElementProbe(o *demandRegressionOrg, key string, extra ...string) func(t *testing.T) string {
	paths := append([]string{"/api/v1/elements/" + key}, extra...)
	return func(t *testing.T) string { return demandRegressionSnapshot(t, o.u("admin"), paths...) }
}

// demandRegressionTeam crea un team con il referente indicato e restituisce l'identificativo.
func demandRegressionTeam(o *demandRegressionOrg, name, lead string) string {
	body := map[string]any{"name": name}
	if lead != "" {
		body["lead_id"] = o.u(lead).member
	}
	return o.u("admin").do("POST", "/api/v1/teams", body, http.StatusCreated)["id"].(string)
}

var (
	demandRegressionAIReady    = map[string]bool{}
	demandRegressionAIProvider = map[string]any{} // fornitore finto per organizzazione
)
