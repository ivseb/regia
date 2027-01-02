//go:build devtools

// Ambiente e aiuti per le prove delle sezioni «Da fare».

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
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// addPerson aggiunge una persona all'organizzazione di «Da fare» e la fa entrare.
func (e *todoEnv) addPerson(name string, in tenant.MemberInput) *user {
	e.t.Helper()
	in.TenantSlug, in.Email, in.Name, in.Password = e.slug, name+"@"+e.slug+".test", strings.ToUpper(name[:1])+name[1:], testPassword
	if _, err := tenant.AddMember(context.Background(), needDB(e.t), in); err != nil {
		e.t.Fatal(err)
	}
	u := login(e.t, e.srv.URL, name+"@"+e.slug+".test", testPassword)
	e.users[name] = u
	return u
}

type todoEnv struct {
	t     *testing.T
	slug  string
	ten   tenant.Created
	srv   *httptest.Server
	api   *api.Server
	users map[string]*user
}

func (e *todoEnv) tx(fn func(tx pgx.Tx) error) {
	e.t.Helper()
	if err := needDB(e.t).InTenant(context.Background(), e.ten.TenantID, db.TenantOpts{Finance: true}, fn); err != nil {
		e.t.Fatal(err)
	}
}

// toPrioritization porta una richiesta nuova (con sponsor e stima) fino a Prioritizzazione, presa da dm1.
func (e *todoEnv) toPrioritization(title string) string {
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

func newTodoEnv(t *testing.T) *todoEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("dfs-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision, knowledge.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Da fare", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	people := map[string]tenant.MemberInput{
		"req":    {Roles: []string{"editor"}},
		"dm1":    {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"dm2":    {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"pmo":    {Roles: []string{"viewer"}, Groups: []string{"PMO"}},
		"pm":     {Roles: []string{"viewer"}},
		"spo":    {Roles: []string{"viewer"}},
		"lead":   {Roles: []string{"viewer"}},
		"vendor": {},
		"anna":   {Roles: []string{"viewer"}},
		"altro":  {Roles: []string{"viewer"}},
	}
	for name, in := range people {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", strings.ToUpper(name[:1])+name[1:], testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	kb := knowledge.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Knowledge: kb,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &todoEnv{t: t, slug: slug, ten: ten, srv: srv, api: apiSrv, users: map[string]*user{}}
	e.users["admin"] = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	for name := range people {
		e.users[name] = login(t, srv.URL, name+"@"+slug+".test", testPassword)
	}
	return e
}

// section restituisce le voci di una sezione di «Da fare» per la persona.
func (e *todoEnv) section(who, name string) []map[string]any {
	e.t.Helper()
	out := []map[string]any{}
	for _, it := range e.users[who].do("GET", "/api/v1/todo", nil, http.StatusOK)[name].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

// find cerca la voce dell'elemento (per id o chiave) nella sezione.
func (e *todoEnv) find(who, name, ref string) map[string]any {
	e.t.Helper()
	for _, it := range e.section(who, name) {
		if it["id"] == ref || it["key"] == ref {
			return it
		}
	}
	return nil
}

// setUpProject: il progetto nato dalla richiesta approvata non ha PM né piano, e «Da fare» propone di
// impostarlo invece di «Avvia l'esecuzione». Qui gli si danno il PM e una milestone.
func (e *todoEnv) setUpProject(pm, requestID string) {
	e.t.Helper()
	it := e.find(pm, "requests", requestID)
	if it == nil || it["kind"] != "project_setup" || it["step"] != nil || it["context_key"] == nil {
		e.t.Fatalf("progetto da impostare: %v", it)
	}
	prj := it["context_key"].(string)
	admin := e.users["admin"]
	admin.do("PUT", "/api/v1/elements/"+prj+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": e.users[pm].member}, http.StatusOK)
	if it := e.find(pm, "requests", requestID); it == nil || it["kind"] != "project_setup" {
		e.t.Fatalf("progetto con il PM ma senza piano: %v", it)
	}
	admin.do("POST", "/api/v1/projects/"+prj+"/items", map[string]any{"kind": "milestone", "title": "Collaudo", "date": "2031-06-30"}, http.StatusCreated)
}

func (e *todoEnv) count(who, name string) int {
	e.t.Helper()
	return int(e.users[who].do("GET", "/api/v1/todo/count", nil, http.StatusOK)[name].(float64))
}

func (e *todoEnv) move(who, id, to, comment string) {
	e.t.Helper()
	e.users[who].do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to, "comment": comment}, http.StatusOK)
}
