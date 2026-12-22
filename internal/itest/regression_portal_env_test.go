//go:build devtools

package itest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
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
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Prove di regressione del portale: chi apre richieste dal portale ha il permesso più basso
// (portal.submit), quindi qui contano i dinieghi. Il banco prepara due organizzazioni sullo stesso
// server; per ogni rotta che scrive si prova che chi ha il permesso riesce, che chi non lo ha (o non è
// il proprietario del dato) riceve un diniego senza cambiare nulla, e che una persona dell'altra
// organizzazione, con lo stesso ruolo di chi riesce, non tocca niente della prima.

var portalRegressionSeq atomic.Int64

// portalRegressionEnv: un server e due organizzazioni. L'archivio dei file serve agli allegati delle bozze.
type portalRegressionEnv struct {
	d    *db.DB
	base string
	a, b *portalRegressionOrg
}

// portalRegressionOrg: un'organizzazione con le persone che il portale distingue.
// owner e other hanno solo il permesso del portale; viewer legge soltanto; manager segue le richieste
// (gruppo Demand management); admin amministra.
type portalRegressionOrg struct {
	t        *testing.T
	env      *portalRegressionEnv
	slug     string
	tenantID string
	// unit è l'unità richiedente che il modulo del portale chiede all'invio.
	unit    string
	admin   *user
	owner   *user
	other   *user
	viewer  *user
	manager *user
}

func newPortalRegressionEnv(t *testing.T) *portalRegressionEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
		FilesDir: t.TempDir(), MaxUploadBytes: 1 << 20,
	})
	hs := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(apiSrv.Close)
	e := &portalRegressionEnv{d: d, base: hs.URL}
	stamp := strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	mk := func(prefix string) *portalRegressionOrg {
		slug := prefix + "-" + stamp + "-" + string(rune('a'+portalRegressionSeq.Add(1)%26))
		ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Portale " + slug, AdminEmail: "admin@" + slug + ".test",
			AdminPassword: testPassword, Provision: api.Provisioners()})
		if err != nil {
			t.Fatal(err)
		}
		o := &portalRegressionOrg{t: t, env: e, slug: slug, tenantID: ten.TenantID}
		for name, in := range map[string]tenant.MemberInput{
			"owner":   {MemberType: "requester", Roles: []string{"requester"}, Name: "Rita Richiedente"},
			"other":   {MemberType: "requester", Roles: []string{"requester"}, Name: "Aldo Altro"},
			"viewer":  {Roles: []string{"viewer"}, Name: "Livia Lettrice"},
			"manager": {Roles: []string{"editor"}, Groups: []string{"Demand management"}, Name: "Dario Demand"},
		} {
			in.TenantSlug, in.Email, in.Password = slug, name+"@"+slug+".test", testPassword
			if _, err := tenant.AddMember(ctx, d, in); err != nil {
				t.Fatal(err)
			}
		}
		if err := d.Owner.QueryRow(ctx, `insert into org_units (tenant_id, name) values ($1, 'Vendite') returning id::text`, ten.TenantID).Scan(&o.unit); err != nil {
			t.Fatal(err)
		}
		o.admin = login(t, hs.URL, "admin@"+slug+".test", testPassword)
		o.owner = login(t, hs.URL, "owner@"+slug+".test", testPassword)
		o.other = login(t, hs.URL, "other@"+slug+".test", testPassword)
		o.viewer = login(t, hs.URL, "viewer@"+slug+".test", testPassword)
		o.manager = login(t, hs.URL, "manager@"+slug+".test", testPassword)
		return o
	}
	e.a, e.b = mk("pra"), mk("prb")
	return e
}

// bind restituisce l'organizzazione con le sessioni legate al test indicato: i sottotest falliscono
// sul proprio test e non su quello che li ha lanciati.
func (o *portalRegressionOrg) bind(t *testing.T) *portalRegressionOrg {
	c := *o
	c.t = t
	for _, u := range []**user{&c.admin, &c.owner, &c.other, &c.viewer, &c.manager} {
		v := **u
		v.t = t
		*u = &v
	}
	return &c
}

// scalar esegue una query che restituisce un testo; $1 è sempre l'identificativo dell'organizzazione.
func (o *portalRegressionOrg) scalar(query string, args ...any) string {
	o.t.Helper()
	var s string
	if err := o.env.d.Owner.QueryRow(context.Background(), query, append([]any{o.tenantID}, args...)...).Scan(&s); err != nil {
		o.t.Fatalf("%s: %v", query, err)
	}
	return s
}

func (o *portalRegressionOrg) newDraft(u *user, title string) string {
	o.t.Helper()
	return u.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "type": "business_request", "title": title,
		"data": map[string]any{"description": "Serve per " + title, "requesting_unit_id": o.unit}, "step": 0}, http.StatusCreated)["id"].(string)
}

// submit apre una richiesta dal portale come u; restituisce identificativo e chiave.
func (o *portalRegressionOrg) submit(u *user, title string) (id, key string) {
	o.t.Helper()
	el := u.do("POST", "/api/v1/portal/drafts/"+o.newDraft(u, title)+"/submit", nil, http.StatusCreated)
	return el["id"].(string), el["key"].(string)
}

func (o *portalRegressionOrg) transition(u *user, id, to, comment string) {
	o.t.Helper()
	body := map[string]any{"to": to}
	if comment != "" {
		body["comment"] = comment
	}
	u.do("POST", "/api/v1/elements/"+id+"/transitions", body, http.StatusOK)
}

// portalRegressionCall è la chiamata da provare con i dati già preparati.
type portalRegressionCall struct {
	method, path string
	body         any
	// file: se non è vuoto la chiamata carica questo contenuto come allegato (multipart).
	file string
	// ref e ref2 sono gli identificativi dei dati preparati, per la fotografia.
	ref, ref2 string
}

func portalRegressionDo(u *user, c portalRegressionCall) rawResp {
	if c.file == "" {
		return u.doRaw(c.method, c.path, c.body)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "prova.txt")
	_, _ = fw.Write([]byte(c.file))
	_ = mw.Close()
	req, _ := http.NewRequest(c.method, u.base+c.path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := u.c.Do(req)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return rawResp{status: resp.StatusCode, body: string(raw)}
}

type portalRegressionDenial struct {
	label string
	who   func(o *portalRegressionOrg) *user
	want  int
}

// portalRegressionCase: una rotta che scrive e come provarla.
type portalRegressionCase struct {
	route   string
	prepare func(o *portalRegressionOrg) portalRegressionCall
	// actor: chi riesce, con lo stesso ruolo nelle due organizzazioni.
	actor func(o *portalRegressionOrg) *user
	want  int
	// state: i dati che la rotta tocca, come testo; deve cambiare quando la chiamata riesce.
	state  func(o *portalRegressionOrg, c portalRegressionCall) string
	denied []portalRegressionDenial
	// isolated: lo stato che riceve la persona dell'altra organizzazione con gli identificativi della prima.
	isolated int
	// scoped: la rotta non porta identificativi, la persona dell'altra organizzazione riesce ma solo nella sua.
	scoped bool
	// readOnly: la rotta è una POST che non scrive; riuscendo non cambia nulla.
	readOnly bool
}

func portalRegressionRun(t *testing.T, mode string, cases []portalRegressionCase) {
	env := newPortalRegressionEnv(t)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			a, b := env.a.bind(t), env.b.bind(t)
			call := c.prepare(a)
			before := c.state(a, call)
			switch mode {
			case "allowed":
				r := portalRegressionDo(c.actor(a), call)
				r.expect(t, c.want)
				after := c.state(a, call)
				if c.readOnly && after != before {
					t.Fatalf("la rotta non deve scrivere ma i dati sono cambiati:\n prima: %s\n dopo:  %s", before, after)
				}
				if !c.readOnly && after == before {
					t.Fatalf("la chiamata è riuscita (%d) ma i dati non sono cambiati: %s", r.status, after)
				}
			case "denied":
				for _, dn := range c.denied {
					portalRegressionDo(dn.who(a), call).expect(t, dn.want)
					if after := c.state(a, call); after != before {
						t.Fatalf("%s: negata ma i dati sono cambiati:\n prima: %s\n dopo:  %s", dn.label, before, after)
					}
				}
			case "isolated":
				want := c.isolated
				if c.scoped {
					want = c.want
				}
				portalRegressionDo(c.actor(b), call).expect(t, want)
				if after := c.state(a, call); after != before {
					t.Fatalf("l'altra organizzazione ha cambiato i dati della prima:\n prima: %s\n dopo:  %s", before, after)
				}
			}
		})
	}
}

// portalRegressionRoutes elenca le rotte che scrivono e portano «portal» nel percorso, come sono registrate.
func portalRegressionRoutes(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, rt := range apiRoutes(t) {
		if rt.method != "GET" && strings.Contains(rt.path, "portal") {
			out = append(out, rt.method+" "+rt.path)
		}
	}
	return out
}

// portalRegressionExceptions: rotte con «portal» nel percorso provate altrove o che non si possono provare qui.
var portalRegressionExceptions = map[string]string{
	"POST /api/v1/supplier-portal/ops/requests": "vive nel gestore DevSecOps (api/devsecops): la prova spetta a chi ha quell'area",
}

func TestRegressionPortalCoversWritingRoutes(t *testing.T) {
	covered := map[string]bool{portalRegressionSupplierRoute: true}
	for _, set := range [][]portalRegressionCase{portalRegressionDraftCases(), portalRegressionRequestCases(), portalRegressionCatalogCases()} {
		for _, c := range set {
			covered[c.route] = true
		}
	}
	routes := portalRegressionRoutes(t)
	if len(routes) < 20 {
		t.Fatalf("trovate solo %d rotte che scrivono: la scansione non funziona più", len(routes))
	}
	var missing []string
	for _, r := range routes {
		if !covered[r] && portalRegressionExceptions[r] == "" {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("rotte che scrivono senza prova di regressione né eccezione motivata:\n  %s", strings.Join(missing, "\n  "))
	}
	for r := range portalRegressionExceptions {
		found := false
		for _, x := range routes {
			found = found || x == r
		}
		if !found {
			t.Errorf("l'eccezione %q non corrisponde più a nessuna rotta", r)
		}
	}
}

// portalRegressionJSONString legge un campo di testo dal corpo di una risposta.
func portalRegressionJSONString(t *testing.T, body, field string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("risposta non JSON: %s", body)
	}
	s, _ := m[field].(string)
	if s == "" {
		t.Fatalf("manca il campo %q: %s", field, body)
	}
	return s
}

func (o *portalRegressionOrg) exec(query string, args ...any) {
	o.t.Helper()
	if _, err := o.env.d.Owner.Exec(context.Background(), query, append([]any{o.tenantID}, args...)...); err != nil {
		o.t.Fatalf("%s: %v", query, err)
	}
}
