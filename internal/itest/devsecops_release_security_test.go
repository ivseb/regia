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

// Dettaglio di un rilascio: la sicurezza della versione al rilascio e oggi (un'analisi prima del
// rilascio e una dopo), la SBOM, e dove è arrivata la versione (prima pre, poi prod; in pre poi
// sostituita da una versione successiva). Una versione senza analisi è «mai analizzata».
func TestDevsecopsRilascioSicurezza(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "rls-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Rilascio sicuro", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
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
		"PAG;Pagamenti;alta;no;pubblici;;Commercio elettronico\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	pay := map[string]any{"name": "payments-api", "application": "PAG"}
	day := func(n int) time.Time { return time.Now().UTC().AddDate(0, 0, -n).Truncate(time.Second) }
	const cveA, cveB, cveC = "CVE-2026-71001", "CVE-2026-71002", "CVE-2026-71003"
	v := func(id, sev, pkg, fix string, kev bool) map[string]any {
		return map[string]any{"id": id, "severity": sev, "package": pkg, "version": "1.0.0", "fixed_in": fix, "layer": "app", "exploited": kev}
	}
	report := func(version string, at time.Time, vs ...any) {
		push("vuln-reports", map[string]any{"service": pay, "version": version, "scanner": "grype", "scanned_at": at.Format(time.RFC3339), "vulnerabilities": vs})
	}

	// Un'analisi prima del rilascio, poi pre, poi prod, poi un'analisi di oggi con più CVE.
	report("2.0.0", day(12), v(cveA, "critical", "lodash", "4.17.21", false))
	push("releases", map[string]any{"service": pay, "version": "2.0.0", "environment": "pre", "at": day(10).Format(time.RFC3339)})
	push("releases", map[string]any{"service": pay, "version": "2.0.0", "environment": "prod", "at": day(5).Format(time.RFC3339)})
	report("2.0.0", time.Now().UTC(), v(cveA, "critical", "lodash", "4.17.21", false), v(cveB, "high", "express", "", true))
	push("sboms", map[string]any{"service": pay, "version": "2.0.0", "document": map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5",
		"components": []any{map[string]any{"type": "library", "name": "lodash", "version": "4.17.20", "purl": "pkg:npm/lodash@4.17.20"}}}})
	// In pre arriva la 2.1.0 (mai analizzata): la 2.0.0 lì è sostituita.
	push("releases", map[string]any{"service": pay, "version": "2.1.0", "environment": "pre", "at": day(2).Format(time.RFC3339)})
	report("1.9.0", day(1), v(cveC, "critical", "axios", "", false))

	releaseID := func(env, version string) string {
		t.Helper()
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/releases?environment="+env, nil, http.StatusOK)["items"]) {
			if r := obj(it); r["version"] == version && r["service"] == "payments-api" {
				return r["id"].(string)
			}
		}
		t.Fatalf("rilascio %s %s non trovato", env, version)
		return ""
	}
	det := admin.do("GET", "/api/v1/devsecops/releases/"+releaseID("prod", "2.0.0"), nil, http.StatusOK)
	sec := obj(det["security"])
	at, today := obj(sec["at_release"]), obj(sec["today"])
	if at["analyzed"] != true || num(at["critical"]) != 1 || num(at["high"]) != 0 || num(at["kev"]) != 0 || num(at["fixable"]) != 1 {
		t.Fatalf("al rilascio: %s", jsonString(at))
	}
	if today["analyzed"] != true || num(today["critical"]) != 1 || num(today["high"]) != 1 || num(today["kev"]) != 1 || num(today["fixable"]) != 1 {
		t.Fatalf("oggi: %s", jsonString(today))
	}
	if sb := obj(sec["sbom"]); sb["format"] != "cyclonedx" || num(sb["components"]) != 1 {
		t.Fatalf("SBOM: %s", jsonString(sec))
	}
	arrived := list(det["arrived"])
	if len(arrived) != 2 {
		t.Fatalf("dove è arrivata: %s", jsonString(arrived))
	}
	pre, prod := obj(arrived[0]), obj(arrived[1])
	if pre["environment"] != "pre" || pre["current"] != false || pre["replaced_by"] != "2.1.0" || pre["release_id"] == nil {
		t.Fatalf("pre: %s", jsonString(pre))
	}
	if prod["environment"] != "prod" || prod["production"] != true || prod["current"] != true || prod["replaced_by"] != nil {
		t.Fatalf("prod: %s", jsonString(prod))
	}
	if !strings.HasPrefix(pre["at"].(string), day(10).Format("2006-01-02")) {
		t.Fatalf("data di arrivo in pre: %s", jsonString(pre))
	}

	// Una decisione sulla CVE (falso positivo) vale ovunque: oggi non conta più.
	var findingID string
	for _, it := range list(admin.do("GET", "/api/v1/devsecops/vuln/items?limit=50&stage=all&q="+cveB, nil, http.StatusOK)["items"]) {
		if obj(it)["cve"] == cveB {
			findingID, _ = obj(it)["id"].(string)
		}
	}
	if findingID == "" {
		t.Fatalf("finding di %s non trovato", cveB)
	}
	admin.do("POST", "/api/v1/devsecops/vuln/bulk", map[string]any{"ids": []string{findingID}, "action": "false_positive", "note": "Il modulo non è raggiungibile"}, http.StatusOK)
	today = obj(obj(admin.do("GET", "/api/v1/devsecops/releases/"+releaseID("prod", "2.0.0"), nil, http.StatusOK)["security"])["today"])
	if num(today["critical"]) != 1 || num(today["high"]) != 0 || num(today["kev"]) != 0 {
		t.Fatalf("oggi dopo il falso positivo: %s", jsonString(today))
	}

	// La 2.1.0 non ha analisi: «mai analizzata», non pulita; è arrivata solo in pre e ci gira.
	det = admin.do("GET", "/api/v1/devsecops/releases/"+releaseID("pre", "2.1.0"), nil, http.StatusOK)
	sec = obj(det["security"])
	if obj(sec["today"])["analyzed"] != false || obj(sec["at_release"])["analyzed"] != false || sec["sbom"] != nil {
		t.Fatalf("2.1.0 mai analizzata: %s", jsonString(sec))
	}
	if a := list(det["arrived"]); len(a) != 1 || obj(a[0])["environment"] != "pre" || obj(a[0])["current"] != true {
		t.Fatalf("2.1.0 dove è arrivata: %s", jsonString(a))
	}
}
