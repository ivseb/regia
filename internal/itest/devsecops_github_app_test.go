//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/devtools/fakegithub"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// GitHub App con un clic (manifest flow), contro il finto GitHub: Regia prepara il manifest,
// la pagina lo manda a GitHub, il codice si scambia per App ID e chiave (cifrati), GitHub fa
// installare la App e Regia legge l'installation ID dal ritorno. Poi la App «azioni», con cui
// Regia avvia le operazioni senza token e apre la pull request di Renovate, mentre la App di
// lettura resta in sola lettura.
func TestGitHubAppManifest(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "ghapp-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "GitHub App", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision}}); err != nil {
		t.Fatal(err)
	}
	const wf = ".github/workflows/regia-rescan.yml"
	fg := fakegithub.New()
	fg.BasePath, fg.Enterprise = "/api/v3", "3.15.0"
	fg.AddOwner("esempio", "Organization")
	fg.AddRepo("esempio", "ordini-api")
	fg.SetFile("esempio/ordini-api", "main", wf, []byte("on: workflow_dispatch\n"))
	fgs := httptest.NewServer(fg.Handler())
	defer fgs.Close()

	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []any { l, _ := v.([]any); return l }
	const B = "/api/v1/devsecops/github"

	// Le navigazioni del browser: niente redirect seguiti, stesso cookie di sessione.
	nav := &http.Client{Jar: admin.c.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string) (*http.Response, string) {
		t.Helper()
		resp, err := nav.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	inputRe := regexp.MustCompile(`name="manifest" value="([^"]*)"`)
	actionRe := regexp.MustCompile(`<form id="manifest" method="post" action="([^"]*)"`)
	// page apre la pagina che manda il manifest a GitHub e restituisce indirizzo e manifest.
	page := func(start string) (string, map[string]any, []byte) {
		t.Helper()
		resp, body := get(start)
		if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "form-action "+fgs.URL) {
			t.Fatalf("pagina del manifest: %d %v\n%s", resp.StatusCode, resp.Header, body)
		}
		mi, ai := inputRe.FindStringSubmatch(body), actionRe.FindStringSubmatch(body)
		if mi == nil || ai == nil {
			t.Fatalf("modulo del manifest: %s", body)
		}
		raw := []byte(html.UnescapeString(mi[1]))
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("manifest: %v %s", err, raw)
		}
		return html.UnescapeString(ai[1]), m, raw
	}
	location := func(resp *http.Response) *url.URL {
		t.Helper()
		u, err := url.Parse(resp.Header.Get("Location"))
		if err != nil || resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("redirect atteso: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		return u
	}

	// --- 1. La App di lettura per un'integrazione nuova.
	admin.do("POST", B+"/app-manifest", map[string]any{"kind": "read", "base_url": fgs.URL}, http.StatusUnprocessableEntity) // serve l'account
	st := admin.do("POST", B+"/app-manifest", map[string]any{"kind": "read", "base_url": fgs.URL, "owner": "esempio", "name": "GitHub di casa"}, http.StatusOK)
	if st["owner_type"] != "organization" || st["webhook"] != false || !strings.HasPrefix(st["start_url"].(string), B+"/app-manifest/start?state=") {
		t.Fatalf("inizio del manifest: %v", st)
	}
	state := st["state"].(string)
	action, m, raw := page(st["start_url"].(string))
	if action != fgs.URL+"/organizations/esempio/settings/apps/new?state="+state {
		t.Fatalf("pagina di GitHub: %s", action)
	}
	perms := obj(m["default_permissions"])
	if perms["contents"] != "read" || perms["checks"] != "read" || perms["pull_requests"] != "read" || perms["actions"] != "read" ||
		m["redirect_url"] != srv.URL+B+"/app-manifest/callback" || m["setup_url"] != srv.URL+B+"/app-manifest/setup" || m["public"] != false {
		t.Fatalf("manifest di lettura: %s", raw)
	}
	for k, v := range perms {
		if v != "read" {
			t.Fatalf("la App di lettura chiede %s: %s", k, v)
		}
	}
	if h := obj(m["hook_attributes"]); h["active"] != false || !strings.HasPrefix(h["url"].(string), srv.URL+B+"/webhook/") {
		t.Fatalf("webhook nel manifest: %v", h)
	}
	// Uno stato inventato non apre niente.
	if resp, _ := get(B + "/app-manifest/start?state=inventato"); location(resp).Query().Get("app") != "errore" {
		t.Fatal("stato inventato accettato")
	}

	// La persona conferma su GitHub: Regia scambia il codice e manda a installare la App.
	code, err := fg.ManifestCode(raw)
	if err != nil {
		t.Fatal(err)
	}
	resp, _ := get(B + "/app-manifest/callback?code=" + code + "&state=" + state)
	inst := location(resp)
	if !strings.HasPrefix(inst.String(), fgs.URL+"/apps/regia-lettura-esempio/installations/new") || inst.Query().Get("state") != state {
		t.Fatalf("installazione: %s", inst)
	}
	// Il codice vale una volta.
	if resp, _ := get(B + "/app-manifest/callback?code=" + code + "&state=" + state); location(resp).Query().Get("app") != "errore" {
		t.Fatal("codice riusato")
	}
	items := list(admin.do("GET", B+"/integrations", nil, http.StatusOK)["items"])
	if len(items) != 1 {
		t.Fatalf("integrazioni: %v", items)
	}
	it := obj(items[0])
	id := it["id"].(string)
	cfg := obj(it["config"])
	if it["active"] != false || it["app_pending"] != true || it["has_private_key"] != true || it["has_webhook_secret"] != true ||
		cfg["auth_mode"] != "app" || cfg["installation_id"] != nil || it["name"] != "GitHub di casa" ||
		it["app_install_url"] != fgs.URL+"/apps/regia-lettura-esempio/installations/new" {
		t.Fatalf("integrazione in attesa: %s", jsonString(it))
	}
	if strings.Contains(jsonString(it), "PRIVATE KEY") || strings.Contains(jsonString(it), "whsec-finto") {
		t.Fatal("segreti nella risposta")
	}
	appID := cfg["app_id"].(string)

	// Un installation ID che non è di nessuna App di Regia si rifiuta.
	if resp, _ := get(B + "/app-manifest/setup?installation_id=999999&setup_action=install&state=" + state); location(resp).Query().Get("app") != "errore" {
		t.Fatal("installazione estranea accettata")
	}
	instID := fg.InstallApp(appID)
	resp, _ = get(B + "/app-manifest/setup?installation_id=" + instID + "&setup_action=install&state=" + state)
	if q := location(resp).Query(); q.Get("app") != "installata" || q.Get("integrazione") != id || q.Get("tipo") != "read" {
		t.Fatalf("ritorno dall'installazione: %v", q)
	}
	it = admin.do("GET", B+"/integrations/"+id, nil, http.StatusOK)
	if cfg = obj(it["config"]); it["active"] != true || it["app_pending"] != false || cfg["installation_id"] != instID || it["actions_app"] != "none" {
		t.Fatalf("integrazione installata: %s", jsonString(it))
	}
	if tr := admin.do("POST", B+"/integrations/"+id+"/test", nil, http.StatusOK); tr["ok"] != true || !strings.Contains(tr["message"].(string), "Regia lettura esempio") {
		t.Fatalf("prova di connessione con la App nuova: %v", tr)
	}

	// --- 2. Il servizio, il repository associato e un'azione del catalogo senza token.
	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini", "code": "ORD"}, http.StatusCreated)
	admin.do("POST", B+"/integrations/"+id+"/discover", nil, http.StatusOK)
	var repoID string
	for _, r := range list(admin.do("GET", B+"/integrations/"+id+"/repositories", nil, http.StatusOK)["items"]) {
		if obj(r)["full_name"] == "esempio/ordini-api" {
			repoID = obj(r)["id"].(string)
		}
	}
	if repoID == "" {
		t.Fatal("repository non scoperto")
	}
	admin.do("POST", B+"/integrations/"+id+"/repositories/accept", map[string]any{"ids": []string{repoID}}, http.StatusOK)
	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "ordini-api", "repository": "esempio/ordini-api", "provider": "github", "application": "ORD"},
		"version": "1.0.0", "environment": "staging", "at": "2026-11-30T09:00:00Z"}, http.StatusAccepted)
	const O = "/api/v1/devsecops/ops"
	admin.do("PUT", O+"/settings", map[string]any{"per_service_hour": 50, "per_tenant_hour": 100, "window_minutes": 0}, http.StatusOK)
	act := admin.do("POST", O+"/catalog", map[string]any{"kind": "rescan", "engine": "github", "integration_id": id, "workflow": wf, "ref": "main"}, http.StatusCreated)
	if act["state"] != "read_only" || act["trigger_via"] != "" {
		t.Fatalf("azione senza credenziale di avvio: %s", jsonString(act))
	}
	actID := act["id"].(string)

	// --- 3. La App «azioni»: scrittura, nessun webhook, solo sui repository scelti.
	admin.do("POST", B+"/app-manifest", map[string]any{"kind": "actions"}, http.StatusUnprocessableEntity) // serve l'integrazione
	st = admin.do("POST", B+"/app-manifest", map[string]any{"kind": "actions", "integration_id": id}, http.StatusOK)
	_, m, raw = page(st["start_url"].(string))
	perms = obj(m["default_permissions"])
	if perms["actions"] != "write" || perms["contents"] != "write" || perms["pull_requests"] != "write" || perms["workflows"] != "write" || m["hook_attributes"] != nil {
		t.Fatalf("manifest delle azioni: %s", raw)
	}
	code, _ = fg.ManifestCode(raw)
	resp, _ = get(B + "/app-manifest/callback?code=" + code + "&state=" + st["state"].(string))
	if !strings.Contains(location(resp).Path, "/apps/regia-azioni-esempio/installations/new") {
		t.Fatalf("installazione delle azioni: %s", resp.Header.Get("Location"))
	}
	it = admin.do("GET", B+"/integrations/"+id, nil, http.StatusOK)
	if cfg = obj(it["config"]); it["actions_app"] != "pending" || cfg["auth_mode"] != "app" || cfg["installation_id"] != instID {
		t.Fatalf("App delle azioni in attesa: %s", jsonString(it))
	}
	// Installata più tardi da GitHub: il ritorno senza stato si riconosce lo stesso.
	resp, _ = get(B + "/app-manifest/setup?setup_action=install&installation_id=" + fg.InstallApp(cfg["actions_app_id"].(string)))
	if q := location(resp).Query(); q.Get("app") != "installata" || q.Get("tipo") != "actions" {
		t.Fatalf("ritorno dall'installazione delle azioni: %v", q)
	}
	if it = admin.do("GET", B+"/integrations/"+id, nil, http.StatusOK); it["actions_app"] != "ready" {
		t.Fatalf("App delle azioni: %s", jsonString(it))
	}
	// Modificare l'integrazione non scollega la App delle azioni.
	upd := map[string]any{"name": "GitHub di casa", "base_url": fgs.URL, "owners": []string{"esempio"}, "auth_mode": "app", "app_id": appID,
		"installation_id": instID, "update_authors": []string{"robot-casa"}}
	admin.do("PATCH", B+"/integrations/"+id, upd, http.StatusNoContent)
	if it = admin.do("GET", B+"/integrations/"+id, nil, http.StatusOK); it["actions_app"] != "ready" || obj(it["config"])["app_slug"] != "regia-lettura-esempio" {
		t.Fatalf("dopo la modifica: %s", jsonString(it))
	}

	// --- 4. Le operazioni partono con la App «azioni», senza token.
	if a := admin.do("GET", O+"/catalog", nil, http.StatusOK); obj(list(a["items"])[0])["trigger_via"] != "app" || obj(list(a["items"])[0])["state"] != "unapproved" {
		t.Fatalf("azione con la App: %s", jsonString(a))
	}
	// Un secondo servizio il cui repository non ha il file del workflow: la verifica lo dice come
	// «file assente», non come errore di lettura.
	bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "sito-statico", "repository": "esempio/sito-statico", "provider": "github", "application": "ORD"},
		"version": "1.0.0", "environment": "staging", "at": "2026-11-30T09:00:00Z"}, http.StatusAccepted)
	chk := admin.do("POST", O+"/catalog/"+actID+"/check", nil, http.StatusOK)
	files := map[string]map[string]any{}
	for _, f := range list(chk["files"]) {
		files[obj(f)["service"].(string)] = obj(f)
	}
	if f := files["sito-statico"]; f == nil || f["missing"] != true || f["error"] != "" || f["sha"] != "" {
		t.Fatalf("repository senza il file: %s", jsonString(chk["files"]))
	}
	if f := files["ordini-api"]; f == nil || f["missing"] != false || f["error"] != "" {
		t.Fatalf("repository con il file: %s", jsonString(chk["files"]))
	}
	sha := obj(list(chk["files"])[0])["sha"].(string)
	admin.do("POST", O+"/catalog/"+actID+"/approve", map[string]any{"sha": sha}, http.StatusOK)
	op := admin.do("POST", O+"/requests", map[string]any{"kind": "rescan", "service": "ordini-api"}, http.StatusAccepted)
	if op["status"] != "running" || op["run_url"] != fgs.URL+"/esempio/ordini-api/actions/workflows/regia-rescan.yml" {
		t.Fatalf("operazione con la App: %s", jsonString(op))
	}
	if ds := fg.Dispatches(); len(ds) != 1 || ds[0].Ref != "main" || ds[0].Workflow != "regia-rescan.yml" || ds[0].Inputs["regia_operation"] != op["code"] {
		t.Fatalf("avvii: %+v", ds)
	}

	// --- 5. La pull request di Renovate la apre la App «azioni» (quella di lettura non scrive).
	if v := admin.do("GET", "/api/v1/devsecops/renovate/services/ordini-api", nil, http.StatusOK); v["pull_request_repository"] != "esempio/ordini-api" {
		t.Fatalf("Renovate del servizio: %s", jsonString(v))
	}
	pr := admin.do("POST", "/api/v1/devsecops/renovate/services/ordini-api/propose", nil, http.StatusOK)
	pulls := fg.Pulls("esempio/ordini-api")
	if len(pulls) != 1 || !strings.HasPrefix(pulls[0].Head, "regia/renovate-") || pulls[0].Base != "main" || len(list(pr["proposals"])) != 1 {
		t.Fatalf("pull request di Renovate: %+v %s", pulls, jsonString(pr))
	}

	// --- 6. Scollegata la App «azioni», l'azione torna in sola lettura.
	admin.do("DELETE", B+"/integrations/"+id+"/actions-app", nil, http.StatusNoContent)
	if a := admin.do("GET", O+"/catalog", nil, http.StatusOK); obj(list(a["items"])[0])["state"] != "read_only" {
		t.Fatalf("azione dopo aver scollegato la App: %s", jsonString(a))
	}
	if r := admin.do("POST", O+"/requests", map[string]any{"kind": "rescan", "service": "ordini-api"}, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.ops_read_only" {
		t.Fatalf("avvio senza credenziale: %s", jsonString(r))
	}
	// Il registro dice cosa è successo, senza segreti.
	audit := jsonString(admin.do("GET", "/api/v1/audit?limit=200", nil, http.StatusOK))
	for _, a := range []string{"devsecops.github.app_created", "devsecops.github.app_installed", "devsecops.github.actions_app_removed"} {
		if !strings.Contains(audit, a) {
			t.Fatalf("registro senza %s", a)
		}
	}
	if strings.Contains(audit, "PRIVATE KEY") {
		t.Fatal("chiave privata nel registro")
	}
}
