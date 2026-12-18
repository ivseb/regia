//go:build devtools

package itest

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	gtconn "regia/internal/modules/devsecops/connectors/gitea"
	"regia/internal/platform/auth"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/tenant"
)

// Gitea alla pari di GitHub per le operazioni (DevSecOps: workflow_dispatch di Gitea
// Actions) e per Renovate (lettura del renovate.json e proposta con una pull request),
// contro un Gitea finto in httptest. Il token di lettura dell'integrazione legge i file; l'avvio
// usa solo il token di avvio dell'azione; la pull request parte sempre da un branch nuovo.

const gtSetup = "token-di-avvio-del-finto-gitea"

type gtDispatch struct {
	Path   string
	Auth   string
	Ref    string            `json:"ref"`
	Inputs map[string]string `json:"inputs"`
}

type gtChange struct {
	Branch    string `json:"branch"`
	NewBranch string `json:"new_branch"`
	Message   string `json:"message"`
	Files     []struct {
		Operation string `json:"operation"`
		Path      string `json:"path"`
		Content   string `json:"content"`
		SHA       string `json:"sha"`
	} `json:"files"`
}

type gtPull struct {
	Head  string `json:"head"`
	Base  string `json:"base"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// fakeGiteaOps è il finto Gitea: proprietario acme con il repository acme/ordini, i file per
// ramo, l'avvio dei workflow e le scritture di Renovate (registrate per i controlli).
type fakeGiteaOps struct {
	mu         sync.Mutex
	files      map[string]string // ramo + "|" + percorso → contenuto
	dispatched []gtDispatch
	changes    []gtChange
	pulls      []gtPull
	readOnly   bool // il token dell'integrazione non può scrivere
}

func blobSHA(content string) string {
	h := sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(content), content)))
	return hex.EncodeToString(h[:])
}

func (f *fakeGiteaOps) set(branch, path, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[branch+"|"+path] = content
}

func (f *fakeGiteaOps) snapshot() ([]gtDispatch, []gtChange, []gtPull) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.dispatched), slices.Clone(f.changes), slices.Clone(f.pulls)
}

func (f *fakeGiteaOps) server() *httptest.Server {
	mux := http.NewServeMux()
	var base string
	fail := func(w http.ResponseWriter, status int, msg string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"message":%q}`, msg)
	}
	read := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "token "+gtToken {
				fail(w, http.StatusUnauthorized, "token is required")
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /api/v1/orgs/acme", read(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"id":1,"username":"acme"}`)) }))
	mux.HandleFunc("GET /api/v1/orgs/acme/repos", read(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "1" {
			_, _ = w.Write([]byte(`[]`))
			return
		}
		_, _ = w.Write([]byte(`[{"id":11,"name":"ordini","full_name":"acme/ordini","default_branch":"main","html_url":"http://gitea/acme/ordini"}]`))
	}))
	mux.HandleFunc("GET /api/v1/repos/acme/ordini/contents/{path...}", read(func(w http.ResponseWriter, r *http.Request) {
		ref := r.URL.Query().Get("ref")
		f.mu.Lock()
		c, ok := f.files[ref+"|"+r.PathValue("path")]
		f.mu.Unlock()
		if !ok {
			fail(w, http.StatusNotFound, "object does not exist")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"type": "file", "path": r.PathValue("path"), "sha": blobSHA(c), "encoding": "base64",
			"content": base64.StdEncoding.EncodeToString([]byte(c))})
	}))
	mux.HandleFunc("POST /api/v1/repos/acme/ordini/actions/workflows/{wf}/dispatches", func(w http.ResponseWriter, r *http.Request) {
		x := gtDispatch{Path: r.URL.Path, Auth: r.Header.Get("Authorization")}
		_ = json.NewDecoder(r.Body).Decode(&x)
		f.mu.Lock()
		f.dispatched = append(f.dispatched, x)
		f.mu.Unlock()
		if x.Auth != "token "+gtSetup {
			fail(w, http.StatusForbidden, "user should have a permission to write to a repo")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/repos/acme/ordini/contents", read(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.readOnly {
			fail(w, http.StatusForbidden, "user should have a permission to write to a repo")
			return
		}
		var x gtChange
		_ = json.NewDecoder(r.Body).Decode(&x)
		f.changes = append(f.changes, x)
		for _, fl := range x.Files {
			b, _ := base64.StdEncoding.DecodeString(fl.Content)
			f.files[x.NewBranch+"|"+fl.Path] = string(b)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"files":[]}`))
	}))
	mux.HandleFunc("POST /api/v1/repos/acme/ordini/pulls", read(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.readOnly {
			fail(w, http.StatusForbidden, "user should have a permission to write to a repo")
			return
		}
		var x gtPull
		_ = json.NewDecoder(r.Body).Decode(&x)
		f.pulls = append(f.pulls, x)
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"number":%d,"html_url":"%s/acme/ordini/pulls/%d"}`, len(f.pulls)+6, base, len(f.pulls)+6)
	}))
	s := httptest.NewServer(mux)
	base = s.URL
	return s
}

// newGTOpsEnv prepara un'organizzazione con l'integrazione Gitea (repository scoperti) e il
// servizio ordini-api su acme/ordini.
func newGTOpsEnv(t *testing.T, prefix string) (admin *user, svc *gtconn.Service, fake *fakeGiteaOps, fakeURL string, base string, tenantID, integrationID string) {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := prefix + "-" + strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Gitea " + slug, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	fake = &fakeGiteaOps{files: map[string]string{}}
	fs := fake.server()
	t.Cleanup(fs.Close)
	eng := engine.New()
	ap := approval.Register(eng)
	box := secretbox.Random()
	as := auth.NewService(d, time.Hour)
	as.SetSecretBox(box)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	svc = gtconn.New(gtconn.Options{DB: d, Box: box, AllowPrivate: true, Log: log, Timeout: 5 * time.Second})
	srv := api.New(api.Options{
		DB: d, Auth: as, Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng), Log: log,
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, SecretBox: box, Gitea: svc, FilesDir: t.TempDir(),
	})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	t.Cleanup(svc.WaitIdle)
	admin = login(t, hs.URL, "admin@"+slug+".test", testPassword)
	integ := admin.do("POST", gtAPI+"/integrations", map[string]any{"name": "Gitea di casa", "base_url": fs.URL, "owners": []string{"acme"},
		"token": gtToken, "private_network": true}, http.StatusCreated)
	integrationID = integ["id"].(string)
	if res := admin.do("POST", gtAPI+"/integrations/"+integrationID+"/discover", nil, http.StatusOK); res["found"].(float64) != 1 {
		t.Fatalf("scoperta: %v", res)
	}
	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, hs.URL, pipeTok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "ordini-api", "repository": "acme/ordini", "provider": "gitea"}, "version": "1.0.0", "environment": "staging", "at": "2026-11-30T09:00:00Z"}, http.StatusAccepted)
	return admin, svc, fake, fs.URL, hs.URL, ten.TenantID, integrationID
}

func TestDevsecopsOperazioniGitea(t *testing.T) {
	admin, svc, fake, fakeURL, base, tenantID, integID := newGTOpsEnv(t, "opsgt")
	const O = "/api/v1/devsecops/ops"
	const wf = ".gitea/workflows/regia-rescan.yml"
	fake.set("main", wf, "on: workflow_dispatch\n")
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []any { l, _ := v.([]any); return l }
	admin.do("PUT", O+"/settings", map[string]any{"per_service_hour": 50, "per_tenant_hour": 100, "window_minutes": 0}, http.StatusOK)

	// Il catalogo offre il motore gitea; serve l'integrazione e il file sta in .gitea/workflows
	// (o .github/workflows).
	cat := admin.do("GET", O+"/catalog", nil, http.StatusOK)
	if !slices.Contains(list(cat["engines"]), any("gitea")) {
		t.Fatalf("motori del catalogo: %s", jsonString(cat["engines"]))
	}
	in := map[string]any{"kind": "rescan", "name": "Rilancia l'analisi", "engine": "gitea", "workflow": wf, "ref": "main", "trigger_token": gtSetup}
	admin.do("POST", O+"/catalog", in, http.StatusUnprocessableEntity)
	in["integration_id"] = integID
	for _, bad := range []string{"regia-rescan.yml", ".gitlab/workflows/regia-rescan.yml", ".gitea/regia-rescan.yml"} {
		in["workflow"] = bad
		if r := admin.do("POST", O+"/catalog", in, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.ops_workflow" {
			t.Fatalf("percorso %s: %s", bad, jsonString(r))
		}
	}
	in["workflow"] = wf
	act := admin.do("POST", O+"/catalog", in, http.StatusCreated)
	id := act["id"].(string)
	if act["trigger_set"] != true || act["trigger_via"] != "token" || act["state"] != "unapproved" {
		t.Fatalf("azione creata: %s", jsonString(act))
	}
	approve := func() string {
		t.Helper()
		chk := admin.do("POST", O+"/catalog/"+id+"/check", nil, http.StatusOK)
		f := list(chk["files"])
		if len(f) != 1 || obj(f[0])["sha"] == "" || obj(f[0])["error"] != "" {
			t.Fatalf("verifica del file su Gitea: %s", jsonString(chk))
		}
		sha := obj(f[0])["sha"].(string)
		admin.do("POST", O+"/catalog/"+id+"/approve", map[string]any{"sha": sha}, http.StatusOK)
		return sha
	}
	sha := approve()
	if sha != blobSHA("on: workflow_dispatch\n") {
		t.Fatalf("SHA letto: %s", sha)
	}

	// Avvio: workflow_dispatch sul ramo del catalogo, con gli input di Regia e il token di avvio.
	rescan := map[string]any{"kind": "rescan", "service": "ordini-api"}
	op := admin.do("POST", O+"/requests", rescan, http.StatusAccepted)
	if op["status"] != "running" || op["engine"] != "gitea" || op["sha"] != sha || op["run_url"] != fakeURL+"/acme/ordini/actions?workflow=regia-rescan.yml" {
		t.Fatalf("operazione su Gitea: %s", jsonString(op))
	}
	if s, _, _ := fake.snapshot(); len(s) != 1 || s[0].Ref != "main" || s[0].Inputs["regia_operation"] != op["code"] || s[0].Auth != "token "+gtSetup ||
		s[0].Path != "/api/v1/repos/acme/ordini/actions/workflows/regia-rescan.yml/dispatches" {
		t.Fatalf("chiamate di avvio: %+v", s)
	}
	ciTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI stato", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, base, ciTok, "POST", O+"/requests/"+op["id"].(string)+"/status", map[string]any{"status": "succeeded"}, http.StatusOK)

	// Il file cambia nel repository: la richiesta si blocca e Gitea non viene chiamato.
	fake.set("main", wf, "on: workflow_dispatch\njobs: {}\n")
	if r := admin.do("POST", O+"/requests", rescan, http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.ops_sha_changed" {
		t.Fatalf("file cambiato su Gitea: %s", jsonString(r))
	}
	if s, _, _ := fake.snapshot(); len(s) != 1 {
		t.Fatalf("avvio con il file cambiato: %+v", s)
	}
	if approve() == sha {
		t.Fatal("lo SHA del file cambiato è uguale al precedente")
	}

	// Un token di avvio senza il permesso di scrittura: l'operazione fallisce e lo dice.
	admin.do("PATCH", O+"/catalog/"+id, map[string]any{"trigger_token": "token-senza-permessi"}, http.StatusOK)
	if r := admin.do("POST", O+"/requests", rescan, http.StatusAccepted); r["status"] != "failed" || r["reason"] != "engine_error" ||
		!strings.Contains(r["detail"].(string), "permesso di scrittura sul repository") {
		t.Fatalf("token di avvio senza permesso: %s", jsonString(r))
	}
	// Il token di lettura dell'integrazione non è mai servito ad avviare.
	s, _, _ := fake.snapshot()
	if len(s) != 2 || slices.ContainsFunc(s, func(d gtDispatch) bool { return d.Auth == "token "+gtToken }) {
		t.Fatalf("avvii: %+v", s)
	}
	// Senza token l'azione torna in sola lettura; il connettore stesso rifiuta di avviare.
	if a := admin.do("PATCH", O+"/catalog/"+id, map[string]any{"remove_trigger_token": true}, http.StatusOK); a["trigger_set"] != false || a["trigger_via"] != "" || a["state"] != "read_only" {
		t.Fatalf("token tolto: %s", jsonString(a))
	}
	if _, err := svc.DispatchWorkflow(context.Background(), tenantID, integID, "acme/ordini", wf, "main", "", nil); err == nil || !strings.Contains(err.Error(), "manca la credenziale di avvio") {
		t.Fatalf("avvio senza token: %v", err)
	}
	if s, _, _ := fake.snapshot(); len(s) != 2 {
		t.Fatalf("avvii dopo il token tolto: %+v", s)
	}
}

func TestDevsecopsOperazioniGiteaRenovate(t *testing.T) {
	admin, _, fake, fakeURL, _, _, _ := newGTOpsEnv(t, "rnvgt")
	const R = "/api/v1/devsecops/renovate/services/ordini-api"
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []any { l, _ := v.([]any); return l }

	// La pull request si apre con il connettore Gitea.
	v := admin.do("GET", R, nil, http.StatusOK)
	if v["pull_request_repository"] != "acme/ordini" || v["pull_request_via"] != "gitea" {
		t.Fatalf("connettore della pull request: %s", jsonString(v))
	}
	// Mai letto: il file non è noto.
	if obj(v["comparison"])["status"] != "unknown" || v["missing_read_at"] != nil {
		t.Fatalf("prima della lettura: %s", jsonString(v))
	}
	// Nessun file di configurazione nel repository: letto, il file non c'è (non «non noto»).
	v = admin.do("POST", R+"/read", nil, http.StatusOK)
	if v["current"] != nil || obj(v["comparison"])["status"] != "missing" || v["missing_read_at"] == nil {
		t.Fatalf("lettura senza file: %s", jsonString(v))
	}
	if again := admin.do("GET", R, nil, http.StatusOK); obj(again["comparison"])["status"] != "missing" {
		t.Fatalf("lettura senza file, riletta: %s", jsonString(again))
	}
	// Il file c'è (in .gitea): si legge dal ramo principale.
	fake.set("main", ".gitea/renovate.json", `{"extends":["config:recommended"]}`)
	v = admin.do("POST", R+"/read", nil, http.StatusOK)
	cur := obj(v["current"])
	if cur["path"] != ".gitea/renovate.json" || cur["source"] != "connector" || obj(v["comparison"])["status"] != "different" || v["missing_read_at"] != nil {
		t.Fatalf("lettura del file: %s", jsonString(v))
	}

	// Senza il permesso di scrittura: 403 e niente scritture.
	fake.mu.Lock()
	fake.readOnly = true
	fake.mu.Unlock()
	if r := admin.do("POST", R+"/propose", nil, http.StatusForbidden); r["code"] != "renovate.no_write" {
		t.Fatalf("proposta senza scrittura: %s", jsonString(r))
	}
	fake.mu.Lock()
	fake.readOnly = false
	fake.mu.Unlock()

	// La proposta: un branch nuovo dal ramo principale, un commit che aggiorna il file, una pull request.
	v = admin.do("POST", R+"/propose", nil, http.StatusOK)
	_, ch, pulls := fake.snapshot()
	if len(ch) != 1 || ch[0].Branch != "main" || !strings.HasPrefix(ch[0].NewBranch, "regia/renovate-") || ch[0].NewBranch == "main" ||
		len(ch[0].Files) != 1 || ch[0].Files[0].Operation != "update" || ch[0].Files[0].Path != ".gitea/renovate.json" ||
		ch[0].Files[0].SHA != blobSHA(`{"extends":["config:recommended"]}`) {
		t.Fatalf("commit della proposta: %+v", ch)
	}
	if got, _ := base64.StdEncoding.DecodeString(ch[0].Files[0].Content); string(got) != v["content"] {
		t.Fatalf("contenuto proposto: %s", got)
	}
	if len(pulls) != 1 || pulls[0].Head != ch[0].NewBranch || pulls[0].Base != "main" || !strings.Contains(pulls[0].Body, "non si unisce da sola") {
		t.Fatalf("pull request: %+v", pulls)
	}
	p := obj(list(v["proposals"])[0])
	if p["url"] != fakeURL+"/acme/ordini/pulls/7" || p["branch"] != ch[0].NewBranch || p["repository"] != "acme/ordini" {
		t.Fatalf("proposta registrata: %s", jsonString(v["proposals"]))
	}

	// Il ramo principale ha già la configurazione (unita fuori da Regia): il connettore se ne
	// accorge, 409, nessuna scrittura; dopo la rilettura il confronto dice «allineato».
	fake.set("main", ".gitea/renovate.json", v["content"].(string))
	if r := admin.do("POST", R+"/propose", nil, http.StatusConflict); r["code"] != "renovate.aligned" {
		t.Fatalf("proposta già allineata: %s", jsonString(r))
	}
	v = admin.do("POST", R+"/read", nil, http.StatusOK)
	if obj(v["comparison"])["status"] != "aligned" {
		t.Fatalf("confronto dopo la rilettura: %s", jsonString(v["comparison"]))
	}
	if r := admin.do("POST", R+"/propose", nil, http.StatusConflict); r["code"] != "renovate.aligned" {
		t.Fatalf("proposta con il confronto allineato: %s", jsonString(r))
	}
	if _, ch, pulls := fake.snapshot(); len(ch) != 1 || len(pulls) != 1 {
		t.Fatalf("scritture dopo l'allineamento: %+v %+v", ch, pulls)
	}
	// Nessuna scrittura sul ramo principale.
	for _, c := range ch {
		if c.NewBranch == "" || c.NewBranch == c.Branch {
			t.Fatalf("scrittura sul ramo principale: %+v", c)
		}
	}
}
