//go:build devtools

package itest

import (
	"context"
	"encoding/json"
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

	"regia/internal/api"
	"regia/internal/devtools/fakegithub"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	gtconn "regia/internal/modules/devsecops/connectors/gitea"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/requirements"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/tenant"
)

// Aggiornamenti delle dipendenze senza job nel CI: i connettori GitHub e Gitea leggono le pull
// request aperte dai robot (renovate[bot], dependabot[bot] e gli autori in più) e le consegnano
// al modulo con lo stesso modello dell'invio del CI. Chiudono solo gli aggiornamenti dello stesso
// motore e non riscrivono niente se l'insieme non è cambiato.

// robotGitea è un Gitea finto con un repository (acme/magazzino) e le sue pull request aperte.
type robotGitea struct {
	mu    sync.Mutex
	pulls []map[string]any
}

func (g *robotGitea) set(p ...map[string]any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pulls = p
}

func (g *robotGitea) server() *httptest.Server {
	now := time.Now().UTC().Format(time.RFC3339)
	mux := http.NewServeMux()
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "token "+gtToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			h(w, r)
		}
	}
	first := func(r *http.Request) bool { p := r.URL.Query().Get("page"); return p == "" || p == "1" }
	mux.HandleFunc("GET /api/v1/version", auth(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"version":"1.22.3"}`)) }))
	mux.HandleFunc("GET /api/v1/user", auth(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"id":1,"login":"regia"}`)) }))
	mux.HandleFunc("GET /api/v1/orgs/acme", auth(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"id":1,"username":"acme"}`)) }))
	mux.HandleFunc("GET /api/v1/orgs/acme/repos", auth(func(w http.ResponseWriter, r *http.Request) {
		if !first(r) {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		_, _ = w.Write([]byte(`[{"id":21,"name":"magazzino","full_name":"acme/magazzino","default_branch":"main","html_url":"http://gitea/acme/magazzino"}]`))
	}))
	mux.HandleFunc("GET /api/v1/repos/acme/magazzino/releases", auth(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`[]`)) }))
	mux.HandleFunc("GET /api/v1/repos/acme/magazzino/commits/main/status", auth(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(fmt.Sprintf(`{"state":"success","sha":%q,"statuses":[{"id":1,"status":"success","context":"ci / test","updated_at":%q,"created_at":%q}]}`,
			strings.Repeat("e", 40), now, now)))
	}))
	mux.HandleFunc("GET /api/v1/repos/acme/magazzino/pulls", auth(func(w http.ResponseWriter, r *http.Request) {
		out := []map[string]any{}
		if r.URL.Query().Get("state") == "open" && first(r) {
			g.mu.Lock()
			out = append(out, g.pulls...)
			g.mu.Unlock()
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	return httptest.NewServer(mux)
}

func giteaPull(n int, author, title, branch, body string) map[string]any {
	return map[string]any{"number": n, "title": title, "body": body, "html_url": fmt.Sprintf("http://gitea/acme/magazzino/pulls/%d", n),
		"created_at": "2026-12-01T03:00:00Z", "user": map[string]any{"login": author}, "head": map[string]any{"ref": branch}}
}

func TestDevsecopsAggiornamentiRobot(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "robot-" + strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Robot " + slug, AdminEmail: "admin@" + slug + ".test", AdminName: "Amministratrice",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	fg := fakegithub.New()
	fg.BasePath, fg.Enterprise = "/api/v3", "3.15.0"
	fg.AddRepo("esempio", "ordini-api")
	fgs := httptest.NewServer(fg.Handler())
	defer fgs.Close()
	gtFake := &robotGitea{}
	gts := gtFake.server()
	defer gts.Close()

	eng := engine.New()
	ap := approval.Register(eng)
	req := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, req)
	box := secretbox.Random()
	as := auth.NewService(d, time.Hour)
	as.SetSecretBox(box)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	gh := ghconn.New(ghconn.Options{DB: d, Box: box, Ingestor: dso, Dev: true, AllowPrivate: true, Log: log, Timeout: 5 * time.Second,
		Sleep: func(context.Context, time.Duration) error { return nil }})
	gt := gtconn.New(gtconn.Options{DB: d, Box: box, Ingestor: dso, Dev: true, AllowPrivate: true, Log: log, Timeout: 5 * time.Second})
	srv := api.New(api.Options{DB: d, Auth: as, Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Requirements: req, Devsecops: dso, GitHub: gh, Gitea: gt, Log: log, Web: os.DirFS(t.TempDir()), Version: "test", Dev: true,
		SessionTTL: time.Hour, SecretBox: box})
	hs := httptest.NewServer(srv.Handler())
	defer hs.Close()
	defer srv.Close()
	defer gh.WaitIdle()
	defer gt.WaitIdle()
	admin := login(t, hs.URL, "admin@"+slug+".test", testPassword)
	for _, a := range []map[string]any{{"name": "Ordini", "code": "ORD"}, {"name": "Magazzino", "code": "MAG"}} {
		admin.do("POST", "/api/v1/architecture/applications", a, http.StatusCreated)
	}
	events := func() int {
		var n int
		if err := d.Owner.QueryRow(ctx, "select count(*) from audit_log where tenant_id = $1 and action = 'devsecops.dependency_updates'", ten.TenantID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	type upd struct {
		Ref, Engine, UpdateType string
		Packages                []devsecops.DepPackage
	}
	updates := func(service string) map[string]upd {
		t.Helper()
		out := map[string]upd{}
		res := admin.do("GET", "/api/v1/devsecops/dependency-updates?service="+url.QueryEscape(service), nil, http.StatusOK)
		raw, _ := json.Marshal(res["items"])
		var items []struct {
			Ref        string                 `json:"ref"`
			Engine     string                 `json:"engine"`
			UpdateType string                 `json:"update_type"`
			Packages   []devsecops.DepPackage `json:"packages"`
		}
		if err := json.Unmarshal(raw, &items); err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			out[it.Ref] = upd{it.Ref, it.Engine, it.UpdateType, it.Packages}
		}
		return out
	}
	refs := func(m map[string]upd) []string {
		var out []string
		for k := range m {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	// associate scopre i repository di un'integrazione e conferma le proposte; restituisce il servizio.
	associate := func(base, id, full string) string {
		t.Helper()
		admin.do("POST", base+"/integrations/"+id+"/discover", nil, http.StatusOK)
		var repo map[string]any
		for _, it := range admin.do("GET", base+"/integrations/"+id+"/repositories", nil, http.StatusOK)["items"].([]any) {
			if r := it.(map[string]any); r["full_name"] == full {
				repo = r
			}
		}
		if repo == nil || repo["status"] != "suggested" {
			t.Fatalf("%s non proposto: %v", full, repo)
		}
		admin.do("POST", base+"/integrations/"+id+"/repositories/accept", map[string]any{"ids": []string{repo["id"].(string)}}, http.StatusOK)
		for _, it := range admin.do("GET", base+"/integrations/"+id+"/repositories", nil, http.StatusOK)["items"].([]any) {
			if r := it.(map[string]any); r["full_name"] == full {
				if n, _ := r["service_name"].(string); n != "" {
					return n
				}
			}
		}
		t.Fatalf("%s senza servizio", full)
		return ""
	}
	type stats struct {
		DependencyUpdates int      `json:"dependency_updates"`
		Errors            []string `json:"errors"`
		Warnings          []string `json:"warnings"`
	}
	sincronizza := func(base, id string, wait func()) (string, stats) {
		t.Helper()
		admin.do("POST", base+"/integrations/"+id+"/sync", nil, http.StatusAccepted)
		wait()
		run := admin.do("GET", base+"/integrations/"+id+"/runs", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)
		raw, _ := json.Marshal(run["stats"])
		var st stats
		_ = json.Unmarshal(raw, &st)
		status, _ := run["status"].(string)
		if status == "error" {
			t.Fatalf("sincronizzazione in errore: %s", jsonString(run))
		}
		return status, st
	}

	// ---- GitHub
	const GH = "/api/v1/devsecops/github"
	ghID := admin.do("POST", GH+"/integrations", map[string]any{
		"name": "GitHub di prova", "base_url": fgs.URL, "owners": []string{"esempio"}, "auth_mode": "app",
		"app_id": fg.AppID, "installation_id": fg.InstallationID, "private_key": fg.PrivateKeyPEM(), "webhook_secret": "segreto-del-webhook-di-prova",
		"private_network": true, "update_authors": []string{"regia-robot"},
	}, http.StatusCreated)["id"].(string)
	ordini := associate(GH, ghID, "esempio/ordini-api")

	// Il CI manda un aggiornamento con un altro motore: il connettore non lo chiude.
	ciTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, hs.URL, ciTok, "POST", "/api/v1/devsecops/dependency-updates", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": ordini}, "engine": "snyk",
		"updates": []map[string]any{{"ref": "snyk-fix-123", "title": "Correzione di Snyk", "update_type": "patch",
			"packages": []map[string]any{{"name": "minimist", "from": "1.2.5", "to": "1.2.8"}}}}}, http.StatusAccepted)

	const full = "esempio/ordini-api"
	fg.AddPull(full, "renovate[bot]", "chore(deps): update module golang.org/x/net to v0.33.0", "renovate/golang.org-x-net-0.x",
		"| Package | Type | Update | Change |\n|---|---|---|---|\n| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | require | minor | `v0.30.0` -> `v0.33.0` |\n")
	dep := fg.AddPull(full, "dependabot[bot]", "build(deps): bump lodash from 4.17.20 to 4.17.21 in /web", "dependabot/npm_and_yarn/web/lodash-4.17.21", "")
	fg.AddPull(full, "mario", "Bump express from 3.0.0 to 4.0.0", "mario/express", "")
	fg.AddPull(full, "regia-robot", "Update dependency vite to v6", "renovate/vite-6.x", "")

	before := events()
	status, st := sincronizza(GH, ghID, gh.WaitIdle)
	got := updates(ordini)
	want := []string{"dependabot/npm_and_yarn/web/lodash-4.17.21", "renovate/golang.org-x-net-0.x", "renovate/vite-6.x", "snyk-fix-123"}
	if !slices.Equal(refs(got), want) || st.DependencyUpdates != 3 {
		t.Fatalf("GitHub, prima lettura (%s, %+v): %v", status, st, refs(got))
	}
	if u := got["renovate/golang.org-x-net-0.x"]; u.Engine != "renovate" || u.UpdateType != "minor" || len(u.Packages) != 1 ||
		u.Packages[0] != (devsecops.DepPackage{Name: "golang.org/x/net", From: "v0.30.0", To: "v0.33.0", DepType: "require"}) {
		t.Fatalf("aggiornamento di Renovate: %+v", u)
	}
	if u := got["dependabot/npm_and_yarn/web/lodash-4.17.21"]; u.Engine != "dependabot" || u.UpdateType != "patch" || len(u.Packages) != 1 || u.Packages[0].Name != "lodash" {
		t.Fatalf("aggiornamento di Dependabot: %+v", u)
	}
	if u := got["renovate/vite-6.x"]; u.Engine != "renovate" || u.UpdateType != "major" {
		t.Fatalf("aggiornamento dell'autore in più: %+v", u)
	}
	if n := events() - before; n != 2 {
		t.Fatalf("eventi nel registro alla prima lettura: %d", n)
	}

	// Niente di cambiato: nessuna scrittura.
	before = events()
	if _, st = sincronizza(GH, ghID, gh.WaitIdle); st.DependencyUpdates != 0 || events() != before {
		t.Fatalf("seconda lettura senza cambi: %+v, eventi %d → %d", st, before, events())
	}

	// La pull request di Dependabot si chiude: sparisce; gli altri (e quello del CI) restano.
	fg.ClosePull(full, dep)
	before = events()
	_, st = sincronizza(GH, ghID, gh.WaitIdle)
	got = updates(ordini)
	if want := []string{"renovate/golang.org-x-net-0.x", "renovate/vite-6.x", "snyk-fix-123"}; !slices.Equal(refs(got), want) {
		t.Fatalf("dopo la chiusura: %v (%+v)", refs(got), st)
	}
	if n := events() - before; n != 1 {
		t.Fatalf("eventi dopo la chiusura (solo Dependabot): %d", n)
	}

	// ---- Gitea: il Renovate self-hosted apre le pull request come «renovate» (autore in più).
	const GT = "/api/v1/devsecops/gitea"
	gtID := admin.do("POST", GT+"/integrations", map[string]any{"name": "Gitea locale", "base_url": gts.URL, "owners": []string{"acme"}, "token": gtToken,
		"webhook_secret": "segreto-del-webhook-di-prova", "private_network": true, "update_authors": []string{"renovate"}}, http.StatusCreated)["id"].(string)
	magazzino := associate(GT, gtID, "acme/magazzino")
	gtFake.set(
		giteaPull(1, "renovate", "fix(deps): update rust crate serde to 1.0.200", "renovate/serde-1.x",
			"| Package | Change |\n|---|---|\n| [serde](https://serde.rs) | `1.0.190` -> `1.0.200` |\n"),
		giteaPull(2, "dependabot[bot]", "Bump the go_modules group across 1 directory with 2 updates", "dependabot/go_modules/go_modules-1a2b",
			"Updates `golang.org/x/net` from 0.30.0 to 0.33.0\n\nUpdates `golang.org/x/crypto` from 0.28.0 to 1.0.0\n"),
		giteaPull(3, "luigi", "Update dependency foo to v2", "luigi/foo", ""),
	)
	_, st = sincronizza(GT, gtID, gt.WaitIdle)
	got = updates(magazzino)
	if want := []string{"dependabot/go_modules/go_modules-1a2b", "renovate/serde-1.x"}; !slices.Equal(refs(got), want) || st.DependencyUpdates != 2 {
		t.Fatalf("Gitea, prima lettura: %v (%+v)", refs(got), st)
	}
	if u := got["renovate/serde-1.x"]; u.Engine != "renovate" || u.UpdateType != "patch" || len(u.Packages) != 1 || u.Packages[0].From != "1.0.190" {
		t.Fatalf("Gitea, Renovate self-hosted: %+v", u)
	}
	if u := got["dependabot/go_modules/go_modules-1a2b"]; u.Engine != "dependabot" || u.UpdateType != "major" || len(u.Packages) != 2 {
		t.Fatalf("Gitea, gruppo di Dependabot: %+v", u)
	}
	before = events()
	if _, st = sincronizza(GT, gtID, gt.WaitIdle); st.DependencyUpdates != 0 || events() != before {
		t.Fatalf("Gitea, seconda lettura senza cambi: %+v", st)
	}
	gtFake.set(giteaPull(2, "dependabot[bot]", "Bump the go_modules group across 1 directory with 2 updates", "dependabot/go_modules/go_modules-1a2b",
		"Updates `golang.org/x/net` from 0.30.0 to 0.33.0\n\nUpdates `golang.org/x/crypto` from 0.28.0 to 1.0.0\n"))
	sincronizza(GT, gtID, gt.WaitIdle)
	if got = updates(magazzino); !slices.Equal(refs(got), []string{"dependabot/go_modules/go_modules-1a2b"}) {
		t.Fatalf("Gitea, dopo la chiusura: %v", refs(got))
	}
	// GitHub non è stato toccato dalla sincronizzazione di Gitea.
	if got = updates(ordini); len(got) != 3 {
		t.Fatalf("GitHub dopo Gitea: %v", refs(got))
	}
}
