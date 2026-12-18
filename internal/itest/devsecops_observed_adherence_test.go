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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Aderenza senza politica: la pagina mostra cosa fanno oggi le pipeline (controlli tradotti nel
// catalogo di partenza, quelli sconosciuti con il loro nome, l'esecuzione che li ha riportati,
// analisi e SBOM) e propone una politica precompilata che si salva così com'è; salvata, il
// servizio è aderente.
func TestDevsecopsAderenzaOsservata(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "ado-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Aderenza osservata", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Risk: risk.Register(eng, ap), Devsecops: devsecops.Register(eng, nil),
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
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"LAB;Home lab;bassa;no;pubblici;;Laboratorio\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	svc := map[string]any{"name": "lab-api", "application": "LAB"}
	now := time.Now().UTC().Truncate(time.Second)
	// Due workflow sullo stesso commit: i test e i segreti in uno, l'immagine e un controllo
	// sconosciuto in un altro.
	push("check-runs", map[string]any{"service": svc, "commit": "c1", "run_id": "ci-1", "url": "https://ci.example.test/run/1", "ref": "main", "verdict": "passed",
		"at": now.Add(-2 * time.Hour).Format(time.RFC3339), "checks": []map[string]any{
			{"name": "test", "mode": "block", "outcome": "passed"},
			{"name": "gitleaks", "mode": "warn", "outcome": "passed"},
		}})
	push("check-runs", map[string]any{"service": svc, "commit": "c1", "run_id": "img-1", "url": "https://ci.example.test/run/2", "ref": "main", "verdict": "passed",
		"at": now.Add(-time.Hour).Format(time.RFC3339), "checks": []map[string]any{
			{"name": "trivy", "mode": "warn", "outcome": "passed"},
			{"name": "License check", "mode": "warn", "outcome": "passed"},
		}})
	push("releases", map[string]any{"service": svc, "version": "1.0.0", "commit": "c1", "environment": "prod", "at": now.Format(time.RFC3339)})
	push("vuln-reports", map[string]any{"service": svc, "version": "1.0.0", "scanner": "grype", "scanned_at": now.Format(time.RFC3339), "vulnerabilities": []any{}})

	ad := admin.do("GET", "/api/v1/devsecops/adherence", nil, http.StatusOK)
	if ad["configured"] != false {
		t.Fatalf("senza politica: %v", ad["configured"])
	}
	obs := obj(ad["observed"])
	if obs["catalog"] != "default" || obs["can_configure"] != true || len(list(obs["services"])) != 1 {
		t.Fatalf("osservato: %s", jsonString(obs))
	}
	s := obj(list(obs["services"])[0])
	if s["name"] != "lab-api" || s["application_key"] == nil || obj(s["last_run"])["run_id"] != "img-1" || num(s["runs"]) != 2 {
		t.Fatalf("servizio osservato: %s", jsonString(s))
	}
	checks := map[string]map[string]any{}
	for _, c := range list(s["checks"]) {
		checks[obj(c)["name"].(string)] = obj(c)
	}
	if c := checks["gitleaks"]; c["control"] != "secrets" || c["run_id"] != "ci-1" || c["run_url"] != "https://ci.example.test/run/1" {
		t.Fatalf("gitleaks: %s", jsonString(c))
	}
	if c := checks["trivy"]; c["control"] != "image" || c["run_id"] != "img-1" {
		t.Fatalf("trivy: %s", jsonString(c))
	}
	if c := checks["License check"]; c["control"] != nil {
		t.Fatalf("controllo sconosciuto: %s", jsonString(c))
	}
	if obj(s["vuln"])["detail"] != "grype" || s["sbom"] != nil || obj(s["release"])["detail"] != "prod" {
		t.Fatalf("analisi, SBOM e rilascio: %s", jsonString(s))
	}
	var ctl []string
	for _, c := range list(obs["controls"]) {
		ctl = append(ctl, obj(c)["key"].(string)+"="+jsonString(obj(c)["block"]))
	}
	if strings.Join(ctl, ",") != "test=1,secrets=0,image=0,license_check=0" {
		t.Fatalf("controlli osservati: %s", jsonString(obs["controls"]))
	}

	// La politica precompilata si salva così com'è: test bloccante, segreti, immagine e il
	// controllo nuovo in avviso, il resto spento; il servizio è aderente.
	draft := obj(obs["draft"])
	modes := obj(obj(draft["fallback"])["modes"])
	if modes["test"] != "block" || modes["secrets"] != "warn" || modes["license_check"] != "warn" || modes["sast"] != "off" {
		t.Fatalf("politica precompilata: %s", jsonString(draft))
	}
	admin.do("PUT", "/api/v1/devsecops/policy", map[string]any{"definition": draft, "note": "da quello che fanno le pipeline"}, http.StatusOK)
	ad = admin.do("GET", "/api/v1/devsecops/adherence", nil, http.StatusOK)
	if apps := list(ad["applications"]); len(apps) != 1 || obj(apps[0])["status"] != "aderente" {
		t.Fatalf("aderenza dopo il salvataggio: %s", jsonString(ad["applications"]))
	}
	if obj(ad["observed"])["catalog"] != "policy" {
		t.Fatalf("catalogo dopo il salvataggio: %s", jsonString(obj(ad["observed"])["catalog"]))
	}
}
