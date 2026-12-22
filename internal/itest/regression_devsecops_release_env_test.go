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
	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// dsoReleaseRegressionOrg è un'organizzazione con una persona per ogni ruolo che conta per rilasci e cancelli.
// Il release manager pianifica; il responsabile DevSecOps configura i cancelli (e, con un secondo, li approva);
// l'editor chiede gli override; il lettore legge soltanto; il richiedente non legge gli elementi.
type dsoReleaseRegressionOrg struct {
	slug     string
	tenantID string
	admin    *user
	rm       *user
	dso      *user
	dso2     *user
	ed       *user
	approver *user
	viewer   *user
	outsider *user
	gateTok  string
	writeTok string
	gateCli  *user
	writeCli *user
	// Catalogo: applicazione, spazio di lavoro con due elementi, richiesta e asset con tre componenti.
	appKey, appID, appCode string
	assetKey               string
	reqKey                 string
	controlKey             string
	gateConfigured         bool
	stories                []string
	seq                    int
}

type dsoReleaseRegressionEnv struct {
	t    *testing.T
	d    *db.DB
	base string
	a, b *dsoReleaseRegressionOrg
	// clock è l'istante simulato del gate: lo stesso in tutta la prova, così una finestra non cambia a metà.
	clock atomic.Int64
}

// dsoReleaseRegressionSeq distingue i nomi delle organizzazioni create nello stesso processo.
var dsoReleaseRegressionSeq atomic.Int64

// dsoReleaseRegressionNew prepara due organizzazioni distinte con gli stessi ruoli e lo stesso catalogo.
func dsoReleaseRegressionNew(t *testing.T) *dsoReleaseRegressionEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	stamp := fmt.Sprintf("%d%s", dsoReleaseRegressionSeq.Add(1), strings.ReplaceAll(time.Now().Format("150405.000000"), ".", ""))
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, grc.Provision, work.Provision}
	env := &dsoReleaseRegressionEnv{t: t, d: d}
	orgs := [2]*dsoReleaseRegressionOrg{{slug: "dsorra-" + stamp}, {slug: "dsorrb-" + stamp}}
	roles := map[string][]string{
		"rm": {"release_manager"}, "dso": {"devsecops_admin"}, "dso2": {"devsecops_admin"}, "ed": {"editor"},
		"approver": {"viewer"}, "viewer": {"viewer"}, "outsider": {"requester"},
	}
	for _, o := range orgs {
		ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: o.slug, Name: "Rilasci " + o.slug, AdminEmail: "admin@" + o.slug + ".test", AdminName: "Amministratrice",
			AdminPassword: testPassword, Provision: prov})
		if err != nil {
			t.Fatal(err)
		}
		o.tenantID = ten.TenantID
		for name, rs := range roles {
			mt := ""
			if name == "outsider" {
				mt = "requester"
			}
			if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: o.slug, Email: name + "@" + o.slug + ".test", Name: name, Password: testPassword, Roles: rs, MemberType: mt}); err != nil {
				t.Fatal(err)
			}
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	gs := grc.Register(eng)
	// Martedì 1 dicembre 2026 alle 9:00 a Roma: dentro una finestra feriale, così le regole di orario non intervengono.
	env.clock.Store(time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC).Unix())
	now := func() time.Time { return time.Unix(env.clock.Load(), 0).UTC() }
	rev.Now, rq.Now, dso.Now, gs.Now = now, now, now, now
	srv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev, Requirements: rq, Devsecops: dso, GRC: gs,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
		BaseURL: "https://regia.example.test",
	})
	work.Register(eng)
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	env.base = hs.URL
	env.a, env.b = orgs[0], orgs[1]
	for _, o := range orgs {
		env.loginOrg(o)
	}
	// Il catalogo c'è solo nella prima: l'altra organizzazione non ha niente con cui un identificativo della prima possa coincidere.
	env.seedOrg(env.a)
	env.seedStories(env.b)
	return env
}

func (e *dsoReleaseRegressionEnv) loginOrg(o *dsoReleaseRegressionOrg) {
	e.t.Helper()
	in := func(name string) *user { return login(e.t, e.base, name+"@"+o.slug+".test", testPassword) }
	o.admin, o.rm, o.dso, o.dso2, o.ed = in("admin"), in("rm"), in("dso"), in("dso2"), in("ed")
	o.approver, o.viewer, o.outsider = in("approver"), in("viewer"), in("outsider")
	o.gateTok = o.admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Gate", "scopes": []string{"devsecops.gate"}}, http.StatusCreated)["token"].(string)
	o.writeTok = o.admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Invio", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	o.gateCli = &user{t: e.t, base: e.base, c: &http.Client{Transport: bearerTransport(o.gateTok)}}
	o.writeCli = &user{t: e.t, base: e.base, c: &http.Client{Transport: bearerTransport(o.writeTok)}}
}

// seedOrg crea il catalogo: un'applicazione (con codice), un asset con tre componenti, due elementi in uno spazio e una richiesta.
func (e *dsoReleaseRegressionEnv) seedOrg(o *dsoReleaseRegressionOrg) {
	e.t.Helper()
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	o.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": o.admin.member}, http.StatusCreated)
	o.appCode = "WEB-AR"
	csv := "codice;nome;criticita;team\nWEB-AR;Area riservata;alta;Web\nMAG;Magazzino;alta;Web\nPAG;Pagamenti;alta;Web\n"
	o.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	asset := o.admin.do("POST", "/api/v1/architecture/assets", map[string]any{"name": "Vendere"}, http.StatusCreated)
	for _, a := range list(o.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		if obj(a)["code"] == o.appCode {
			o.appKey = obj(a)["key"].(string)
		}
		o.admin.do("POST", "/api/v1/architecture/assets/"+asset["id"].(string)+"/components", map[string]any{"application_id": obj(a)["id"], "relation": "composed_of"}, http.StatusNoContent)
	}
	o.appID = obj(o.admin.do("GET", "/api/v1/elements/"+o.appKey, nil, http.StatusOK)["element"])["id"].(string)
	o.assetKey = obj(list(o.admin.do("GET", "/api/v1/architecture/assets", nil, http.StatusOK)["items"])[0])["key"].(string)
	o.reqKey = o.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Portale clienti B2B"}, http.StatusCreated)["key"].(string)
	for _, title := range []string{"Login con SPID", "Elenco contratti", "Ricerca polizze", "Stampa certificato"} {
		o.stories = append(o.stories, o.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": title}, http.StatusCreated)["key"].(string))
	}
}

// seedStories dà all'organizzazione solo uno spazio WEB con un elemento: stessa chiave della prima, ma un altro dato.
func (e *dsoReleaseRegressionEnv) seedStories(o *dsoReleaseRegressionOrg) {
	e.t.Helper()
	o.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": o.admin.member}, http.StatusCreated)
	o.stories = append(o.stories, o.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Elemento dell'altra organizzazione"}, http.StatusCreated)["key"].(string))
}

// next dà un numero nuovo: versioni e numeri di change non si ripetono tra i casi della stessa prova.
func (o *dsoReleaseRegressionOrg) next() int {
	o.seq++
	return o.seq
}

// version è una versione nuova e leggibile.
func (o *dsoReleaseRegressionOrg) version() string { return fmt.Sprintf("%d.0.0", 10+o.next()) }

// plan pianifica un rilascio come release manager e ne restituisce l'identificativo.
func (o *dsoReleaseRegressionOrg) plan(extra map[string]any) string {
	o.rm.t.Helper()
	body := map[string]any{"version": o.version(), "application": o.appCode}
	for k, v := range extra {
		body[k] = v
	}
	p := o.rm.do("POST", "/api/v1/devsecops/release-plans", body, http.StatusCreated)
	return p["plan"].(map[string]any)["id"].(string)
}

// declare registra a mano il piano come uscito e restituisce l'identificativo del rilascio.
func (o *dsoReleaseRegressionOrg) declare(planID string) string {
	o.rm.t.Helper()
	d := o.rm.do("POST", "/api/v1/devsecops/release-plans/"+planID+"/declare", map[string]any{"reason": "Rilascio fatto fuori pipeline"}, http.StatusCreated)
	return d["release"].(map[string]any)["id"].(string)
}

// tableDump è l'istantanea di una tabella dell'organizzazione: serve a dimostrare che un diniego non ha toccato niente.
func (e *dsoReleaseRegressionEnv) tableDump(o *dsoReleaseRegressionOrg, tables ...string) string {
	e.t.Helper()
	var sb strings.Builder
	for _, tb := range tables {
		var out string
		q := fmt.Sprintf(`select coalesce(jsonb_agg(to_jsonb(x) order by to_jsonb(x)::text), '[]'::jsonb)::text from %s x where tenant_id = $1`, tb)
		if err := e.d.Owner.QueryRow(context.Background(), q, o.tenantID).Scan(&out); err != nil {
			e.t.Fatal(err)
		}
		sb.WriteString(tb + "=" + out + "\n")
	}
	return sb.String()
}

func (e *dsoReleaseRegressionEnv) count(o *dsoReleaseRegressionOrg, table string) int {
	e.t.Helper()
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), fmt.Sprintf(`select count(*) from %s where tenant_id = $1`, table), o.tenantID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// retarget fa riferire a t gli errori di tutte le persone e dei token: ogni caso gira in un suo sottotest.
func (e *dsoReleaseRegressionEnv) retarget(t *testing.T) {
	e.t = t
	for _, o := range []*dsoReleaseRegressionOrg{e.a, e.b} {
		for _, u := range []*user{o.admin, o.rm, o.dso, o.dso2, o.ed, o.approver, o.viewer, o.outsider, o.gateCli, o.writeCli} {
			u.t = t
		}
	}
}
