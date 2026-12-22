//go:build devtools

// Ambienti e aiuti per le prove dei cambiamenti e delle loro finestre.

package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/change"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

func items(m map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	l, _ := m["items"].([]any)
	for _, it := range l {
		x := it.(map[string]any)
		out[x["key"].(string)] = x
	}
	return out
}

type changeEnv struct {
	t      *testing.T
	d      *db.DB
	ten    tenant.Created
	srv    *httptest.Server
	slug   string
	admin  *user
	ao     *user // responsabile dell'applicazione
	ops    *user // responsabile in esercizio
	ci     *user
	ciTok  string
	dso    *devsecops.Service
	svc    map[string]any
	inTxFn func(fn func(tx pgx.Tx) error)
}

func newChangeEnv(t *testing.T, prefix string, provision []tenant.Provisioner) *changeEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := prefix + "-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Change " + prefix, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ email, name, role string }{{"ci", "ci", "pipeline"}, {"ao", "Resp App", "editor"}, {"ops", "Resp Esercizio", "editor"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: m.email + "@" + slug + ".test", Name: m.name, Password: testPassword, Roles: []string{m.role}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Reviews: rev, Requirements: rq, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
		BaseURL: "https://regia.example.test",
	}).Handler())
	t.Cleanup(srv.Close)
	e := &changeEnv{t: t, d: d, ten: ten, srv: srv, slug: slug, dso: dso}
	e.admin = login(t, srv.URL, "admin@"+slug+".test", testPassword)
	e.ao = login(t, srv.URL, "ao@"+slug+".test", testPassword)
	e.ops = login(t, srv.URL, "ops@"+slug+".test", testPassword)
	e.ci = login(t, srv.URL, "ci@"+slug+".test", testPassword)
	e.ciTok = e.ci.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI"}, http.StatusCreated)["token"].(string)
	e.svc = map[string]any{"name": "polizze-core", "repository": "core/polizze", "provider": "gitlab", "application": "POL"}
	e.inTxFn = func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e *changeEnv) push(path string, body map[string]any) {
	e.t.Helper()
	body["format"] = "regia.devsecops/v1"
	bearerDo(e.t, e.srv.URL, e.ciTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
}

func (e *changeEnv) release(env, version, change string) {
	e.t.Helper()
	e.push("releases", map[string]any{"service": map[string]any{"name": "polizze-core", "application": "POL"}, "version": version, "commit": "abc1234",
		"environment": env, "change_number": change, "change_title": "Titolo da pipeline", "at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)})
}

func (e *changeEnv) eid(key string) string {
	e.t.Helper()
	return e.element(key)["id"].(string)
}

func (e *changeEnv) element(key string) map[string]any {
	e.t.Helper()
	return chgObj(e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"])
}

func (e *changeEnv) gate(change string) (string, string) {
	e.t.Helper()
	body := map[string]any{"format": "regia.devsecops/v1", "application": "POL", "service": "polizze-core", "environment": "prod", "version": "1.0.0",
		"commit": "abc1234", "change": change}
	g := e.admin.do("POST", "/api/v1/devsecops/gate/preview", body, http.StatusOK)
	for _, r := range chgList(g["reasons"]) {
		if chgObj(r)["kind"] == "change_approved" {
			return chgObj(r)["status"].(string), chgObj(r)["message"].(string)
		}
	}
	e.t.Fatalf("manca il motivo del change: %v", g)
	return "", ""
}

func (e *changeEnv) count(sql string) int {
	e.t.Helper()
	var n int
	e.inTxFn(func(tx pgx.Tx) error { return tx.QueryRow(context.Background(), sql).Scan(&n) })
	return n
}

// chgEnv: tre change veri (creati con POST /api/v1/changes e autorizzati dal processo, con l'approvazione del
// responsabile dell'applicazione) che i test ribattezzano CHG-W-1, CHG-W-2 e CHG-W-3 (numero esterno) e di cui
// cambiano classe, finestra e autorizzazione con scritture dirette, per provare le combinazioni del gate.
type chgEnv struct {
	*changeEnv
	ctx       context.Context
	d         *db.DB
	ten       tenant.Created
	req       *user
	rome      *time.Location
	el        map[string]string // CHG-W-n -> id dell'elemento
	keys      map[string]string // CHG-W-n -> chiave dell'elemento (CHG-n)
	exec      func(sql string, args ...any)
	setClock  func(y int, m time.Month, day, h, mi int)
	setChange func(n, cl, start, end, model string, authorized bool)
}

func newChgEnv(t *testing.T, prefix string) *chgEnv {
	t.Helper()
	ce := newChangeEnv(t, prefix, []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, change.Provision})
	ctx := context.Background()
	rome, _ := time.LoadLocation("Europe/Rome")
	var clock atomic.Int64
	e := &chgEnv{changeEnv: ce, ctx: ctx, d: ce.d, ten: ce.ten, rome: rome, el: map[string]string{}, keys: map[string]string{}}
	e.exec = func(sql string, args ...any) {
		t.Helper()
		if _, err := ce.d.Owner.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	ce.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Gestione polizze;alta\nSIN;Sinistri;alta\n"}, http.StatusOK)
	e.req = ce.ao
	for _, n := range []string{"CHG-W-1", "CHG-W-2", "CHG-W-3"} {
		c := ce.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Change " + n, "class": "Normale", "applications": []string{"POL"},
			"window_start": "2025-01-10T20:00:00+01:00", "window_end": "2025-01-10T23:00:00+01:00"}, http.StatusCreated)
		key := c["key"].(string)
		id := ce.eid(key)
		el := ce.element(key)
		ce.admin.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": el["version"], "fields": map[string]any{"strategia_rollback": "Si ripristina la versione precedente."}}, http.StatusOK)
		ce.admin.do("PUT", "/api/v1/elements/"+id+"/stakeholders/application_owner", map[string]any{"member_id": ce.ao.member, "replace": true}, http.StatusOK)
		ce.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "In autorizzazione"}, http.StatusOK)
		reqs := chgList(ce.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"])
		step := chgList(chgObj(reqs[0])["steps"])[0].(map[string]any)["id"].(string)
		ce.ao.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved", "comment": "Va bene"}, http.StatusNoContent)
		if got := ce.element(key)["state"]; got != "Autorizzato" {
			t.Fatalf("%s dopo l'approvazione: %v", key, got)
		}
		e.el[n], e.keys[n] = id, key
		e.exec(`update changes set number = $3 where tenant_id = $1 and element_id = $2`, ce.ten.TenantID, id, n)
	}
	setClock := func(y int, m time.Month, day, h, mi int) {
		clock.Store(time.Date(y, m, day, h, mi, 0, 0, rome).Unix())
	}
	e.setClock = setClock
	setClock(2026, 12, 1, 9, 0) // martedì
	ce.dso.Now = func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	e.setChange = func(n, cl, start, end, model string, authorized bool) {
		t.Helper()
		f := map[string]any{devsecops.FieldChangeStart: start, devsecops.FieldChangeEnd: end, devsecops.FieldChangeModel: model}
		for k, v := range f {
			if v == "" {
				delete(f, k)
			}
		}
		if cl != "" {
			var opt string
			if err := ce.d.Owner.QueryRow(ctx, `select o.id::text from options o join field_defs f on f.tenant_id = o.tenant_id and f.option_set_id = o.option_set_id
				where o.tenant_id = $1 and f.key = $2 and o.name = $3`, ce.ten.TenantID, devsecops.FieldChangeClass, cl).Scan(&opt); err != nil {
				t.Fatal(err)
			}
			f[devsecops.FieldChangeClass] = opt
		}
		raw, _ := json.Marshal(f)
		e.exec(`update elements set fields = (fields - $4::text[]) || $2::jsonb where tenant_id = $3 and id = $1`, e.el[n], string(raw), ce.ten.TenantID,
			[]string{devsecops.FieldChangeStart, devsecops.FieldChangeEnd, devsecops.FieldChangeModel})
		if authorized {
			e.exec(`update changes set authorized_at = now(), authorized_via = 'owner' where tenant_id = $1 and number = $2`, ce.ten.TenantID, n)
		} else {
			e.exec(`update changes set authorized_at = null, authorized_via = null where tenant_id = $1 and number = $2`, ce.ten.TenantID, n)
		}
	}
	return e
}

// keyOf è la chiave dell'elemento di un change.
func (e *chgEnv) keyOf(n string) string {
	var k string
	if err := e.d.Owner.QueryRow(e.ctx, `select ref from elements where tenant_id = $1 and id = $2`, e.ten.TenantID, e.el[n]).Scan(&k); err != nil {
		e.t.Fatal(err)
	}
	return k
}
