//go:build devtools

// Aiuti per le prove di accessi, perimetro, ruoli e revisione degli accessi.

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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/grc"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

func newAccEnv(t *testing.T) *accEnv {
	d := needDB(t)
	ctx := context.Background()
	adminSeq++
	slug := fmt.Sprintf("acc%d-%s", adminSeq, strings.ReplaceAll(time.Now().Format("150405.000000"), ".", ""))
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Accessi " + slug, AdminEmail: "admin@" + slug + ".test", AdminName: "Amministratrice", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, grc.Provision},
	})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	svc := auth.NewService(d, time.Hour)
	srv := api.New(api.Options{
		DB: d, Auth: svc, Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, BaseURL: "https://regia.test",
	})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	e := &accEnv{adminEnv: &adminEnv{t: t, base: hs.URL, slug: slug, ten: ten, auth: svc, eng: eng}, d: d, srv: srv, ctx: ctx}
	e.admin = login(t, hs.URL, "admin@"+slug+".test", testPassword)
	return e
}

func roleAssignment(m map[string]any, roleID string) string {
	for _, r := range cList(m["roles"]) {
		if x := cObj(r); x["id"] == roleID && x["via_group"] == nil {
			return x["assignment_id"].(string)
		}
	}
	return ""
}

func itemsOf(u *user, ref string, query string) []map[string]any {
	out := []map[string]any{}
	for _, it := range cList(u.do("GET", "/api/v1/access-reviews/"+ref+"/items"+query, nil, http.StatusOK)["items"]) {
		out = append(out, cObj(it))
	}
	return out
}

func findItem(items []map[string]any, kind, subject, target string) map[string]any {
	for _, it := range items {
		if it["kind"] == kind && it["subject"] == subject && (target == "" || it["target"] == target) {
			return it
		}
	}
	return nil
}

func c4Server(t *testing.T) *httptest.Server {
	t.Helper()
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: needDB(t), Auth: auth.NewService(needDB(t), time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	t.Cleanup(srv.Close)
	return srv
}

// extra: altri moduli da attivare (con i loro ruoli), per esempio rischi e conformità.
func newRolesEnv(t *testing.T, prefix string, extra ...tenant.Provisioner) *rolesEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	prov := append([]tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}, extra...)
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ruoli", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	people := map[string]tenant.MemberInput{
		"sponsor": {Roles: []string{"viewer"}},
		"dm":      {Roles: []string{"viewer"}, Groups: []string{"Demand management"}},
		"pmo":     {Roles: []string{"viewer"}, Groups: []string{"PMO"}},
		"pm":      {Roles: []string{"viewer"}},
		"altro":   {Roles: []string{"viewer"}},
		"editor":  {Roles: []string{"editor"}},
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
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &rolesEnv{t: t, ten: ten, slug: slug, srv: srv, users: map[string]*user{}}
	for _, n := range []string{"admin", "sponsor", "dm", "pmo", "pm", "altro", "editor"} {
		e.users[n] = login(t, srv.URL, n+"@"+slug+".test", testPassword)
	}
	return e
}

// holders restituisce i titolari del ruolo nel modello dell'editor (id della persona o del gruppo).
func holders(roles map[string]any, role string) []string {
	out := []string{}
	for _, r := range roles["roles"].([]any) {
		m := r.(map[string]any)
		if m["key"] != role {
			continue
		}
		for _, h := range m["holders"].([]any) {
			hm := h.(map[string]any)
			if id, _ := hm["member_id"].(string); id != "" {
				out = append(out, id)
			} else if id, _ := hm["group_id"].(string); id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

func slotOf(roles map[string]any, role string) map[string]any {
	for _, r := range roles["roles"].([]any) {
		if m := r.(map[string]any); m["key"] == role {
			return m
		}
	}
	return nil
}

// unitMember aggiunge una persona senza alcun incarico d'organizzazione.
func unitMember(t *testing.T, e *tracEnv, name string) *user {
	t.Helper()
	email := name + "@" + e.slug + ".test"
	if _, err := tenant.AddMember(context.Background(), testDB, tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: name, Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	return login(t, e.url, email, testPassword)
}

// teamOf dà l'unità del team che lavora nello spazio.
func teamOf(t *testing.T, e *tracEnv, space string) string {
	t.Helper()
	var id string
	if err := testDB.Owner.QueryRow(context.Background(), `select t.id::text from org_units t join spaces s on s.id = t.space_id
		where s.key = $1 and s.tenant_id = $2`, space, e.tenantID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// teamStory crea un team sotto l'unità e una story nel suo spazio; dà la chiave della story.
func teamStory(t *testing.T, e *tracEnv, team, parent, title string) (space, key string) {
	t.Helper()
	id := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": team, "parent_id": parent}, http.StatusCreated)["id"].(string)
	if err := testDB.Owner.QueryRow(context.Background(), `select s.key from spaces s join org_units t on t.space_id = s.id where t.id = $1`, id).Scan(&space); err != nil {
		t.Fatal(err)
	}
	key = e.admin.do("POST", "/api/v1/work/spaces/"+space+"/items", map[string]any{"type": "story", "title": title}, http.StatusCreated)["key"].(string)
	return space, key
}

type accEnv struct {
	*adminEnv
	d   *db.DB
	srv *api.Server
	ctx context.Context
}

// owner esegue SQL con il ruolo di piattaforma (per simulare il tempo che passa o l'IdP).
func (e *accEnv) owner(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Owner.Exec(e.ctx, sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *accEnv) run() {
	e.t.Helper()
	if _, err := e.srv.Access().RunOnce(e.ctx); err != nil {
		e.t.Fatal(err)
	}
}

// Editor dei ruoli nella scheda: chi può cambiare quale ruolo,
// sostituzione e rimozione, il PM tramite SetManager, le richieste riservate, il progetto creato
// dalla richiesta con il PM scelto e «Prendi in carico» che assegna anche il Responsabile.
type rolesEnv struct {
	t     *testing.T
	ten   tenant.Created
	slug  string
	srv   *httptest.Server
	users map[string]*user
}

func (e *rolesEnv) auditCount(action, entityID string) int {
	e.t.Helper()
	var n int
	if err := needDB(e.t).Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2 and entity_id::text = $3`,
		e.ten.TenantID, action, entityID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}
