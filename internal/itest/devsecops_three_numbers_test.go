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
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// I tre numeri delle vulnerabilità.
func TestVulnerabilitiesThreeNumbersOneCount(t *testing.T) {
	d := needDB(t)
	slug := "treconti-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(context.Background(), d, tenant.CreateInput{Slug: slug, Name: slug, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng), Devsecops: devsecops.Register(eng, nil),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir()})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nBOT;Bottega;alta\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write", "devsecops.gate"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"], body["service"] = "regia.devsecops/v1", map[string]any{"name": "bottega-api", "application": "BOT", "repository": "prova/bottega-api", "provider": "gitlab"}
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	at := func(hours float64) string {
		return time.Now().UTC().Add(-time.Duration(hours * float64(time.Hour))).Format(time.RFC3339)
	}

	const shared, mixed, single = "CVE-2026-70001", "CVE-2026-70002", "CVE-2026-70003"
	v := func(cve, sev, pkg, fix string) any {
		return map[string]any{"id": cve, "severity": sev, "package": pkg, "version": "1.0", "fixed_in": fix, "layer": "image"}
	}
	report := func(version string, vs ...any) {
		push("vuln-reports", map[string]any{"version": version, "scanner": "grype", "scanned_at": at(1), "vulnerabilities": vs})
	}
	push("releases", map[string]any{"version": "1.0.0", "at": at(49)})
	push("deployments", map[string]any{"environment": "prod", "version": "1.0.0", "status": "succeeded", "source": "gitops", "external_ref": "p1", "at": at(48)})
	push("deployments", map[string]any{"environment": "staging", "version": "1.1.0", "status": "succeeded", "source": "gitops", "external_ref": "s1", "at": at(3)})
	// Sei righe, tre vulnerabilità: due critiche e una alta.
	report("1.0.0", v(shared, "critical", "libuno", "1.1"), v(shared, "critical", "libdue", "1.1"), v(shared, "critical", "libtre", ""),
		v(mixed, "critical", "libuno", ""), v(mixed, "high", "libdue", "1.1"), v(single, "high", "libuno", ""))
	// La 1.1.0 ne corregge due; della prima resta un pacchetto, quindi non è chiusa.
	report("1.1.0", v(shared, "critical", "libtre", ""))

	// «Da fare» e la pagina Vulnerabilità dicono lo stesso numero di vulnerabilità senza responsabile. Niente è
	// assegnato, quindi sono tutte quelle importanti da correggere o senza correzione; le già corrette no.
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	iv := admin.do("GET", "/api/v1/devsecops/interventions", nil, http.StatusOK)
	tutte, toManage, unowned := 0, 0, 0
	for _, x := range list(iv["items"]) {
		it := obj(x)
		tutte += num(it["distinct"])
		unowned += num(it["unowned_distinct"])
		if num(it["unowned"]) < num(it["unowned_distinct"]) {
			t.Errorf("riga con meno vulnerabilità senza responsabile di quante ne conta nel totale: %v", it)
		}
		if (it["state"] == "todo" || it["state"] == "nofix") && it["important"] == true {
			toManage += num(it["distinct"])
		}
	}
	pagina := num(obj(iv["unowned"])["open"])
	daFare := 0
	if u := obj(admin.do("GET", "/api/v1/todo", nil, http.StatusOK)["unowned_vulns"]); u != nil {
		daFare = num(u["open"])
	}
	if pagina == 0 || daFare != pagina || pagina != toManage {
		t.Errorf("senza responsabile: Da fare %d, pagina %d, righe da gestire %d: devono coincidere e non essere zero", daFare, pagina, toManage)
	}
	// Il collegamento di «Da fare» apre le sole righe senza responsabile: sommate fanno quel numero.
	if unowned != daFare {
		t.Errorf("le righe senza responsabile sommano %d, Da fare dice %d", unowned, daFare)
	}
	// L'elenco per CVE conta le CVE diverse (una per servizio qui): quante sono in tutte le righe della pagina.
	cves := admin.do("GET", "/api/v1/devsecops/vuln/cves", nil, http.StatusOK)
	if num(cves["total"]) != tutte {
		t.Errorf("l'elenco per CVE ne conta %d, la pagina in tutto %d", num(cves["total"]), tutte)
	}
	// Le già corrette nella 1.1.0 si dicono anche nell'elenco, finché non arrivano in produzione; l'altra no.
	readyF := map[string]int{}
	for _, x := range list(cves["items"]) {
		readyF[strings.ToLower(obj(x)["cve"].(string))] = num(obj(x)["ready"])
	}
	if readyF[strings.ToLower(mixed)] != 2 || readyF[strings.ToLower(single)] != 1 || readyF[strings.ToLower(shared)] != 2 {
		t.Errorf("già corrette nell'elenco per CVE: %v", readyF)
	}
}
