//go:build devtools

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
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Le pipeline di un servizio nella scheda dell'applicazione: i workflow con eventi e job, i
// controlli riportati con l'ultimo esito e il link all'esecuzione, e il motivo quando l'elenco
// dei workflow non si può leggere.
func TestDevsecopsServicePipelines(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "pip-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Pipeline", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dso := devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Risk: risk.Register(eng, ap), Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"PAG;Pagamenti;alta;no;pubblici;;Commercio elettronico\nALT;Altra;bassa;no;pubblici;;Commercio elettronico\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	pay := map[string]any{"name": "payments-api", "repository": "acme/payments-api", "application": "PAG"}
	web := map[string]any{"name": "payments-web", "application": "PAG"}
	alt := map[string]any{"name": "altra-api", "application": "ALT"}
	now := time.Now().UTC().Truncate(time.Second)
	push("check-runs", map[string]any{"service": pay, "commit": strings.Repeat("a", 40), "run_id": "1", "url": "https://ci.example.test/runs/1", "verdict": "passed",
		"at": now.Add(-2 * time.Hour).Format(time.RFC3339), "checks": []map[string]any{{"name": "test", "outcome": "passed", "url": "https://ci.example.test/runs/1/test"}}})
	push("check-runs", map[string]any{"service": pay, "commit": strings.Repeat("b", 40), "run_id": "2", "url": "https://ci.example.test/runs/2", "verdict": "failed",
		"at": now.Add(-time.Hour).Format(time.RFC3339), "checks": []map[string]any{{"name": "test", "outcome": "failed", "url": "https://ci.example.test/runs/2/test"},
			{"name": "lint", "outcome": "passed"}}})
	push("releases", map[string]any{"service": web, "version": "1.0.0", "environment": "prod", "at": now.Format(time.RFC3339)})
	push("releases", map[string]any{"service": alt, "version": "1.0.0", "environment": "prod", "at": now.Format(time.RFC3339)})

	actor := engine.Actor{MemberID: admin.member, Permissions: []string{"*"}}
	ingest := func(set contract.WorkflowSet) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return dso.IngestWorkflows(ctx, tx, actor, set) }); err != nil {
			t.Fatal(err)
		}
	}
	ingest(contract.WorkflowSet{Service: contract.Service{Name: "payments-api"}, At: now, Items: []contract.Workflow{
		{ExternalID: "11", Name: "CI", Path: ".github/workflows/ci.yml", State: "active", URL: "https://github.example.test/acme/payments-api/actions/workflows/ci.yml",
			Triggers: []string{"push", "pull_request"}, Jobs: []string{"build", "Prove"}},
		{ExternalID: "12", Name: "Rilascio", Path: ".github/workflows/release.yml", State: "disabled_manually", Triggers: []string{"release"}, Jobs: []string{"publish"}},
	}})
	ingest(contract.WorkflowSet{Service: contract.Service{Name: "payments-web"}, At: now, Unreadable: contract.WorkflowsForbidden})

	keys := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/devsecops/releases", nil, http.StatusOK)["applications"]) {
		keys[obj(a)["code"].(string)] = obj(a)["key"].(string)
	}
	svcs := func() map[string]map[string]any {
		t.Helper()
		out := map[string]map[string]any{}
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/elements/"+keys["PAG"]+"/pipelines", nil, http.StatusOK)["services"]) {
			out[obj(it)["name"].(string)] = obj(it)
		}
		return out
	}
	m := svcs()
	if len(m) != 2 || m["altra-api"] != nil {
		t.Fatalf("servizi dell'applicazione: %v", m)
	}
	p := m["payments-api"]
	wfs := list(p["workflows"])
	if p["workflows_status"] != "ok" || len(wfs) != 2 {
		t.Fatalf("workflow: %v", p)
	}
	if ci := obj(wfs[0]); ci["name"] != "CI" || len(list(ci["triggers"])) != 2 || len(list(ci["jobs"])) != 2 || list(ci["jobs"])[1] != "Prove" {
		t.Fatalf("CI: %v", ci)
	}
	if rel := obj(wfs[1]); rel["state"] != "disabled_manually" || list(rel["triggers"])[0] != "release" {
		t.Fatalf("Rilascio: %v", rel)
	}
	checks := list(p["checks"])
	if len(checks) != 2 {
		t.Fatalf("controlli osservati: %v", p["checks"])
	}
	for _, c := range checks {
		x := obj(c)
		if x["name"] == "test" && (x["outcome"] != "failed" || x["run_url"] != "https://ci.example.test/runs/2" || x["url"] != "https://ci.example.test/runs/2/test") {
			t.Fatalf("ultimo esito di test: %v", x)
		}
	}
	if lr := obj(p["last_run"]); lr["verdict"] != "failed" {
		t.Fatalf("ultima esecuzione: %v", lr)
	}
	if w := m["payments-web"]; w["workflows_status"] != "unreadable" || w["workflows_reason"] != "forbidden" || len(list(w["workflows"])) != 0 || len(list(w["checks"])) != 0 {
		t.Fatalf("servizio senza permesso: %v", w)
	}

	// Una rilettura riuscita sostituisce l'elenco e toglie il motivo.
	ingest(contract.WorkflowSet{Service: contract.Service{Name: "payments-web"}, At: now, Items: []contract.Workflow{{ExternalID: "21", Name: "Sito", Path: ".github/workflows/site.yml", State: "active"}}})
	if w := svcs()["payments-web"]; w["workflows_status"] != "ok" || len(list(w["workflows"])) != 1 {
		t.Fatalf("dopo la rilettura: %v", w)
	}
	// Chi non ha letto nulla: «unknown», non «nessun workflow».
	if a := obj(list(admin.do("GET", "/api/v1/devsecops/elements/"+keys["ALT"]+"/pipelines", nil, http.StatusOK)["services"])[0]); a["workflows_status"] != "unknown" {
		t.Fatalf("servizio mai letto: %v", a)
	}

	// Contesto dell'applicazione: servizi, ultimo rilascio, cosa gira in produzione, vulnerabilità aperte.
	push("deployments", map[string]any{"service": web, "environment": "prod", "version": "1.0.0", "status": "succeeded", "at": now.Format(time.RFC3339), "source": "gitops", "external_ref": "argo/1"})
	push("vuln-reports", map[string]any{"service": web, "version": "1.0.0", "scanner": "grype", "scanned_at": now.Format(time.RFC3339), "vulnerabilities": []any{
		map[string]any{"id": "CVE-2026-73001", "severity": "critical", "package": "lodash", "version": "4.17.20", "layer": "app"},
		map[string]any{"id": "CVE-2026-73002", "severity": "high", "package": "express", "version": "4.0.0", "layer": "app"},
		map[string]any{"id": "CVE-2026-73003", "severity": "low", "package": "left-pad", "version": "1.0.0", "layer": "app"}}})
	cx := admin.do("GET", "/api/v1/devsecops/elements/"+keys["PAG"]+"/context", nil, http.StatusOK)
	if len(list(cx["services"])) != 2 || len(list(cx["repositories"])) != 0 {
		t.Fatalf("contesto, servizi e repository: %v", cx)
	}
	if lr := obj(cx["last_release"]); lr["version"] != "1.0.0" || lr["service"] != "payments-web" || lr["environment"] != "prod" || lr["id"] == "" {
		t.Fatalf("contesto, ultimo rilascio: %v", cx["last_release"])
	}
	if pr := list(cx["production"]); len(pr) != 1 || obj(pr[0])["service"] != "payments-web" || obj(pr[0])["version"] != "1.0.0" {
		t.Fatalf("contesto, produzione: %v", cx["production"])
	}
	if v := obj(cx["vulns"]); v["critical"] != float64(1) || v["high"] != float64(1) {
		t.Fatalf("contesto, vulnerabilità: %v", cx["vulns"])
	}
	// Un'altra applicazione ha il suo rilascio e nessuna vulnerabilità: i numeri non si mescolano.
	other := obj(admin.do("GET", "/api/v1/devsecops/elements/"+keys["ALT"]+"/context", nil, http.StatusOK))
	if obj(other["last_release"])["service"] != "altra-api" || obj(other["vulns"])["critical"] != float64(0) || obj(other["vulns"])["high"] != float64(0) {
		t.Fatalf("contesto di un'altra applicazione: %v", other)
	}
}
