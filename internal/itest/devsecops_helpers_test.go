//go:build devtools

// Ambienti e aiuti per le prove DevSecOps su GitHub, Gitea e rilasci pianificati.

package itest

import (
	"context"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/devtools/fakegithub"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/change"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/tenant"
)

const gtToken = "gitea-token-di-prova"

const gtAPI = "/api/v1/devsecops/gitea"

// recIngestor è un Ingestor finto che registra le chiamate con il tenant della transazione.
type recIngestor struct {
	mu    sync.Mutex
	calls []ingested
	// extra: registro dei commit e workflow, a parte perché non fanno parte di take().
	extra []ingested
}

type ingested struct {
	kind, tenant string
	obj          any
}

func (r *recIngestor) add(ctx context.Context, tx pgx.Tx, kind string, obj any) error {
	var t string
	if err := tx.QueryRow(ctx, "select app_tenant()::text").Scan(&t); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, ingested{kind: kind, tenant: t, obj: obj})
	return nil
}

func (r *recIngestor) IngestCheckRun(ctx context.Context, tx pgx.Tx, _ engine.Actor, c contract.CheckRun) error {
	return r.add(ctx, tx, "check_run", c)
}

func (r *recIngestor) IngestRelease(ctx context.Context, tx pgx.Tx, _ engine.Actor, x contract.Release) error {
	return r.add(ctx, tx, "release", x)
}

func (r *recIngestor) IngestDeployment(ctx context.Context, tx pgx.Tx, _ engine.Actor, d contract.Deployment) error {
	return r.add(ctx, tx, "deployment", d)
}

func (r *recIngestor) IngestSBOM(ctx context.Context, tx pgx.Tx, _ engine.Actor, s contract.SBOM) error {
	return r.add(ctx, tx, "sbom", s)
}

func (r *recIngestor) IngestVulnReport(ctx context.Context, tx pgx.Tx, _ engine.Actor, v contract.VulnReport) error {
	return r.add(ctx, tx, "vulns", v)
}

func (r *recIngestor) IngestService(ctx context.Context, tx pgx.Tx, _ engine.Actor, s contract.Service) error {
	return r.add(ctx, tx, "service", s)
}

func (r *recIngestor) IngestCommitLog(_ context.Context, _ pgx.Tx, _ engine.Actor, s contract.Service, c []contract.Commit) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.extra = append(r.extra, ingested{kind: "commit_log", obj: struct {
		S contract.Service
		C []contract.Commit
	}{s, c}})
	return len(c), nil
}

func (r *recIngestor) IngestWorkflows(_ context.Context, _ pgx.Tx, _ engine.Actor, set contract.WorkflowSet) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.extra = append(r.extra, ingested{kind: "workflows", obj: set})
	return nil
}

// takeExtra restituisce i workflow e i registri dei commit ricevuti dall'ultima volta.
func (r *recIngestor) takeExtra() []ingested {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.extra
	r.extra = nil
	return out
}

// take restituisce le chiamate dall'ultima volta, escluse quelle dei servizi.
func (r *recIngestor) take() []ingested {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ingested
	for _, c := range r.calls {
		if c.kind != "service" {
			out = append(out, c)
		}
	}
	r.calls = nil
	return out
}

func countKind(calls []ingested, kind string) int {
	n := 0
	for _, c := range calls {
		if c.kind == kind {
			n++
		}
	}
	return n
}

type ghEnv struct {
	t     *testing.T
	base  string
	gh    *ghconn.Service
	ing   *recIngestor
	fg    *fakegithub.Server
	fgURL string
	caPEM string
	ten   tenant.Created
	admin *user
	slug  string
}

func newGHEnv(t *testing.T) *ghEnv {
	d := needDB(t)
	ctx := context.Background()
	ghSeq++
	slug := fmt.Sprintf("gh%d-%s", ghSeq, strings.ReplaceAll(time.Now().Format("150405.000000"), ".", ""))
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "GitHub " + slug, AdminEmail: "admin@" + slug + ".test", AdminName: "Amministratrice", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Un finto GitHub Enterprise Server in https (certificato del test, da fidare come CA interna).
	fg := fakegithub.New()
	fg.BasePath, fg.Enterprise = "/api/v3", "3.15.0"
	fakegithub.Demo(fg, time.Now())
	fgs := httptest.NewTLSServer(fg.Handler())
	t.Cleanup(fgs.Close)
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: fgs.Certificate().Raw}))

	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	box := secretbox.Random()
	svc := auth.NewService(d, time.Hour)
	svc.SetSecretBox(box)
	ing := &recIngestor{}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	// Dev falso: la protezione SSRF è attiva; l'operatore consente le reti interne.
	gh := ghconn.New(ghconn.Options{DB: d, Box: box, Ingestor: ing, AllowPrivate: true, Log: log, Timeout: 5 * time.Second,
		Sleep: func(context.Context, time.Duration) error { return nil }})
	srv := api.New(api.Options{
		DB: d, Auth: svc, Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Log: log,
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, SecretBox: box, GitHub: gh,
	})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	t.Cleanup(gh.WaitIdle)
	e := &ghEnv{t: t, base: hs.URL, gh: gh, ing: ing, fg: fg, fgURL: fgs.URL, caPEM: ca, ten: ten, slug: slug}
	e.admin = login(t, hs.URL, "admin@"+slug+".test", testPassword)
	return e
}

func (e *ghEnv) integrationInput(profileID string) map[string]any {
	return map[string]any{
		"name": "GitHub Enterprise", "base_url": e.fgURL, "owners": []string{"esempio"}, "auth_mode": "app",
		"app_id": e.fg.AppID, "installation_id": e.fg.InstallationID, "private_key": e.fg.PrivateKeyPEM(),
		"webhook_secret": "segreto-del-webhook-di-prova", "profile_id": profileID, "gitops_repositories": []string{"esempio/negozio-gitops"},
		"private_network": true, "ca_certificate": e.caPEM,
	}
}

const ghAPI = "/api/v1/devsecops/github"

func (e *ghEnv) repos(id string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, it := range e.admin.do("GET", ghAPI+"/integrations/"+id+"/repositories", nil, http.StatusOK)["items"].([]any) {
		r := it.(map[string]any)
		out[r["full_name"].(string)] = r
	}
	return out
}

func (e *ghEnv) sync(id string, full bool) map[string]any {
	e.t.Helper()
	q := ""
	if full {
		q = "?full=true"
	}
	e.admin.do("POST", ghAPI+"/integrations/"+id+"/sync"+q, nil, http.StatusAccepted)
	e.gh.WaitIdle()
	runs := e.admin.do("GET", ghAPI+"/integrations/"+id+"/runs", nil, http.StatusOK)["items"].([]any)
	return runs[0].(map[string]any)
}

// setup crea applicazioni, profilo dal preset, integrazione, e associa i repository.
func (e *ghEnv) setup() (integrationID, profileID string) {
	t := e.t
	for _, a := range []map[string]any{{"name": "Ordini", "code": "ORD"}, {"name": "Pagamenti", "code": "PAG"}, {"name": "Catalogo web"}} {
		e.admin.do("POST", "/api/v1/architecture/applications", a, http.StatusCreated)
	}
	profileID = e.admin.do("POST", "/api/v1/devsecops/pipeline-profiles", map[string]any{"preset": profile.PresetGitOpsArgo}, http.StatusCreated)["id"].(string)
	integrationID = e.admin.do("POST", ghAPI+"/integrations", e.integrationInput(profileID), http.StatusCreated)["id"].(string)
	res := e.admin.do("POST", ghAPI+"/integrations/"+integrationID+"/discover", nil, http.StatusOK)
	if res["found"].(float64) != 5 || res["new"].(float64) != 5 {
		t.Fatalf("scoperta: %v", res)
	}
	repos := e.repos(integrationID)
	want := map[string]string{"esempio/ordini-api": "Ordini", "esempio/pagamenti-api": "Pagamenti", "esempio/catalogo-web": "Catalogo web"}
	var ids []string
	for full, app := range want {
		r := repos[full]
		sg, _ := r["suggestion"].(map[string]any)
		if r["status"] != "suggested" || sg == nil || sg["application"].(map[string]any)["name"] != app {
			t.Fatalf("proposta per %s: %v", full, r)
		}
		if full != "esempio/catalogo-web" {
			ids = append(ids, r["id"].(string))
		}
	}
	if repos["esempio/strumenti-interni"]["status"] != "none" || repos["esempio/negozio-gitops"]["status"] != "none" {
		t.Fatalf("proposte inattese: %v %v", repos["esempio/strumenti-interni"], repos["esempio/negozio-gitops"])
	}
	if n := e.admin.do("POST", ghAPI+"/integrations/"+integrationID+"/repositories/accept", map[string]any{"ids": ids}, http.StatusOK)["confirmed"]; n != 2.0 {
		t.Fatalf("conferme: %v", n)
	}
	e.admin.do("PUT", ghAPI+"/integrations/"+integrationID+"/repositories/"+repos["esempio/catalogo-web"]["id"].(string),
		map[string]any{"status": "ignored"}, http.StatusOK)
	return integrationID, profileID
}

// reader è una persona che può leggere ma non gestisce il catalogo.
func (e *ghEnv) reader() *user {
	e.t.Helper()
	if _, err := tenant.AddMember(context.Background(), needDB(e.t), tenant.MemberInput{TenantSlug: e.slug, Email: "lettore@" + e.slug + ".test",
		Name: "Lettore", Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		e.t.Fatal(err)
	}
	return login(e.t, e.base, "lettore@"+e.slug+".test", testPassword)
}

// createPlainMember crea una persona senza ruoli di amministrazione.
func createPlainMember(t *testing.T, e *ghEnv) *user {
	t.Helper()
	res := e.admin.do("POST", "/api/v1/admin/members", map[string]any{
		"email": "persona@" + e.slug + ".test", "display_name": "Persona", "mode": "create", "role_ids": []string{},
	}, http.StatusCreated)
	token := strings.TrimPrefix(res["link"].(map[string]any)["path"].(string), "/password/")
	anonClient(t, e.base).do("POST", "/api/v1/auth/password-reset/"+token, map[string]any{"password": testPassword}, http.StatusNoContent)
	return login(t, e.base, "persona@"+e.slug+".test", testPassword)
}

func appRef(t *testing.T, matrix map[string]any, title string) string {
	t.Helper()
	for _, a := range matrix["apps"].([]any) {
		if m := a.(map[string]any); m["title"] == title {
			return m["ref"].(string)
		}
	}
	t.Fatalf("applicazione %s assente: %s", title, jsonString(matrix["apps"]))
	return ""
}

type avantiEnv struct {
	*changeEnv
	rm, reader *user
}

func newAvantiEnv(t *testing.T, prefix string) *avantiEnv {
	t.Helper()
	e := newChangeEnv(t, prefix, []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, change.Provision})
	for name, role := range map[string]string{"rm": "release_manager", "lettore": "viewer"} {
		if _, err := tenant.AddMember(context.Background(), e.d, tenant.MemberInput{TenantSlug: e.slug, Email: name + "@" + e.slug + ".test", Name: name,
			Password: testPassword, Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
	}
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nSIN;Gestione sinistri;alta\nPOL;Gestione polizze;media\n"}, http.StatusOK)
	return &avantiEnv{changeEnv: e, rm: login(t, e.srv.URL, "rm@"+e.slug+".test", testPassword), reader: login(t, e.srv.URL, "lettore@"+e.slug+".test", testPassword)}
}

func (e *avantiEnv) audits(action string) int {
	e.t.Helper()
	var n int
	if err := e.d.Owner.QueryRow(context.Background(), "select count(*) from audit_log where tenant_id = $1 and action = $2", e.ten.TenantID, action).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// checkGateLinks: ogni link dei motivi (e delle celle) chiede, di un elemento, una scheda che per quel tipo esiste
// (devsecops.GateLinkTabs, uguale a tabsFor di ElementPage.tsx).
func (e *avantiEnv) checkGateLinks(panels ...map[string]any) {
	e.t.Helper()
	seen := map[string]bool{}
	check := func(raw string) {
		if raw == "" {
			return
		}
		u, err := url.Parse(raw)
		if err != nil || !strings.HasPrefix(u.Path, "/e/") || seen[raw] {
			return
		}
		seen[raw] = true
		tab := u.Query().Get("tab")
		if tab == "" {
			return
		}
		key := strings.TrimPrefix(u.Path, "/e/")
		typeKey, _ := chgObj(e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"])["type"].(string)
		if !slices.Contains(devsecops.GateLinkTabs[typeKey], tab) {
			e.t.Errorf("il link %s chiede la scheda «%s», che un elemento di tipo %s non ha", raw, tab, typeKey)
		}
	}
	for _, p := range panels {
		for _, c := range chgList(p["cells"]) {
			o := chgObj(chgObj(c)["outcome"])
			check(str(o["url"]))
			for _, r := range chgList(o["reasons"]) {
				check(str(chgObj(r)["url"]))
			}
		}
	}
}

var ghSeq int
