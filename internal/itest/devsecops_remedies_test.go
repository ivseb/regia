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

// DevSecOps, flusso di correzione: la descrizione dell'avviso dal report, i rimedi raggruppati
// (una libreria con due CVE si porta a una sola versione, i pacchetti di sistema si correggono
// ricostruendo l'immagine, senza correzione si decide) e, dallo SBOM, se un pacchetto è diretto
// o transitivo e chi lo porta.
func TestDevsecopsRimedi(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "rim-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Rimedi", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	now := func() time.Time { return base }
	dso.Now, rk.Now = now, now
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	const V = "/api/v1/devsecops/vuln"

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;personali;;Commercio elettronico\n"}, http.StatusOK)
	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	orders := map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}
	push("releases", map[string]any{"service": orders, "version": "1.0.0", "environment": "prod", "at": "2026-11-30T09:00:00Z"})

	// Un report grype: due CVE su go-jose (corrette in 4.1.5 e 4.1.6), due su pacchetti apk (stessa
	// CVE su busybox e ssl_client), una senza correzione su una libreria.
	match := func(id, sev, desc, pkg, ver, typ, purl, fix string) map[string]any {
		v := map[string]any{"id": id, "severity": sev, "description": desc, "dataSource": "https://avvisi.example/" + id}
		if fix != "" {
			v["fix"] = map[string]any{"versions": []any{fix}, "state": "fixed"}
		}
		return map[string]any{"vulnerability": v, "artifact": map[string]any{"name": pkg, "version": ver, "type": typ, "purl": purl}}
	}
	jose := "pkg:golang/github.com/go-jose/go-jose/v4@v4.1.4"
	push("vuln-reports", map[string]any{"service": orders, "version": "1.0.0", "scanned_at": "2026-12-01T08:00:00Z", "report": map[string]any{"matches": []any{
		match("CVE-2026-50001", "High", "Verifica errata della firma in go-jose", "github.com/go-jose/go-jose/v4", "v4.1.4", "go-module", jose, "4.1.5"),
		match("CVE-2026-50002", "Medium", "Esaurimento della memoria in go-jose", "github.com/go-jose/go-jose/v4", "v4.1.4", "go-module", jose, "4.1.6"),
		match("CVE-2026-50003", "Critical", "Buffer overflow in busybox", "busybox", "1.36.0-r0", "apk", "pkg:apk/alpine/busybox@1.36.0-r0", "1.36.1-r0"),
		match("CVE-2026-50003", "Critical", "Buffer overflow in busybox", "ssl_client", "1.36.0-r0", "apk", "pkg:apk/alpine/ssl_client@1.36.0-r0", "1.36.1-r0"),
		match("CVE-2026-50004", "High", "", "left-pad", "1.0.0", "npm", "pkg:npm/left-pad@1.0.0", ""),
	}}})

	// --- La descrizione e l'indirizzo dell'avviso arrivano nel dettaglio.
	var jid string
	for _, x := range list(admin.do("GET", V+"/items?cve=CVE-2026-50001", nil, http.StatusOK)["items"]) {
		jid = obj(x)["id"].(string)
	}
	if det := admin.do("GET", V+"/items/"+jid, nil, http.StatusOK); det["description"] != "Verifica errata della firma in go-jose" || det["url"] != "https://avvisi.example/CVE-2026-50001" {
		t.Fatalf("avviso nel dettaglio: %s", jsonString(det))
	}
	if left := list(admin.do("GET", V+"/items?cve=CVE-2026-50004", nil, http.StatusOK)["items"]); len(left) != 1 || obj(left[0])["description"] != nil {
		t.Fatalf("senza descrizione resta vuota: %s", jsonString(left))
	}

	// --- Rimedi: tre gruppi di rimedi veri e uno da decidere.
	rem := admin.do("GET", V+"/remedies", nil, http.StatusOK)
	if num(rem["findings"]) != 5 || num(rem["with_fix"]) != 4 {
		t.Fatalf("totali: %s", jsonString(rem))
	}
	by := map[string]map[string]any{}
	for _, x := range list(rem["items"]) {
		r := obj(x)
		by[r["kind"].(string)+"|"+r["package"].(string)] = r
	}
	if len(by) != 3 {
		t.Fatalf("gruppi: %s", jsonString(rem["items"]))
	}
	lib := by["library|github.com/go-jose/go-jose/v4"]
	if num(lib["findings"]) != 2 || num(lib["cve_count"]) != 2 || lib["target"] != "4.1.6" || lib["current"] != "v4.1.4" || lib["jump"] != "patch" || lib["max_severity"] != "high" {
		t.Fatalf("libreria: %s", jsonString(lib))
	}
	if rl := obj(lib["release"]); rl["kind"] != "releases" || rl["url"] != "https://github.com/go-jose/go-jose/releases" {
		t.Fatalf("note di rilascio: %s", jsonString(lib["release"]))
	}
	if w := list(lib["where"]); len(w) != 1 || obj(w[0])["production"] != true {
		t.Fatalf("dove gira: %s", jsonString(lib["where"]))
	}
	img := by["image|"]
	if num(img["findings"]) != 2 || num(img["cve_count"]) != 1 || num(img["package_count"]) != 2 || img["max_severity"] != "critical" || img["target"] != "" {
		t.Fatalf("immagine: %s", jsonString(img))
	}
	if nf := by["no_fix|left-pad"]; nf == nil || num(nf["findings"]) != 1 {
		t.Fatalf("senza correzione: %s", jsonString(rem["items"]))
	}

	// --- Gli stessi filtri dell'elenco: un'altra applicazione non ha nulla; la gravità restringe.
	if r := admin.do("GET", V+"/remedies?severity=critical", nil, http.StatusOK); len(list(r["items"])) != 1 || obj(list(r["items"])[0])["kind"] != "image" {
		t.Fatalf("filtro per gravità: %s", jsonString(r))
	}
	if r := admin.do("GET", V+"/remedies?env=pre", nil, http.StatusOK); len(list(r["items"])) != 0 {
		t.Fatalf("ambiente dove non gira: %s", jsonString(r))
	}
	if r := admin.do("GET", V+"/remedies?env=prod", nil, http.StatusOK); num(r["findings"]) != 5 {
		t.Fatalf("ambiente di produzione: %s", jsonString(r))
	}

	// --- Percorso della dipendenza, dallo SBOM. orders-api: go-jose è portata da go-oidc (transitiva);
	// shop-web: lo SBOM non riporta le dipendenze; legacy: nessuno SBOM.
	web := map[string]any{"name": "shop-web", "repository": "shop/shop-web", "application": "ORD"}
	legacy := map[string]any{"name": "legacy", "repository": "shop/legacy", "application": "ORD"}
	for _, s := range []map[string]any{web, legacy} {
		push("releases", map[string]any{"service": s, "version": "1.0.0", "environment": "prod", "at": "2026-11-30T09:00:00Z"})
	}
	qs := "pkg:npm/qs@6.11.0"
	for _, s := range []map[string]any{web, legacy} {
		push("vuln-reports", map[string]any{"service": s, "version": "1.0.0", "scanned_at": "2026-12-01T08:00:00Z", "report": map[string]any{"matches": []any{
			match("CVE-2026-50005", "High", "Prototype pollution in qs", "qs", "6.11.0", "npm", qs, "6.11.2"),
		}}})
	}
	root := "pkg:golang/example.com/orders@1.0.0"
	oidc := "pkg:golang/github.com/coreos/go-oidc/v3@v3.9.0"
	push("sboms", map[string]any{"service": orders, "version": "1.0.0", "format": "cyclonedx", "document": map[string]any{
		"bomFormat": "CycloneDX", "specVersion": "1.5",
		"metadata": map[string]any{"component": map[string]any{"bom-ref": "root", "name": "orders", "purl": root}},
		"components": []any{
			map[string]any{"bom-ref": "oidc", "name": "github.com/coreos/go-oidc/v3", "version": "v3.9.0", "purl": oidc},
			map[string]any{"bom-ref": "jose", "name": "github.com/go-jose/go-jose/v4", "version": "v4.1.4", "purl": jose, "scope": "optional"},
		},
		"dependencies": []any{
			map[string]any{"ref": "root", "dependsOn": []any{"oidc"}},
			map[string]any{"ref": "oidc", "dependsOn": []any{"jose"}},
		},
	}})
	push("sboms", map[string]any{"service": web, "version": "1.0.0", "format": "cyclonedx", "document": map[string]any{
		"bomFormat": "CycloneDX", "specVersion": "1.5",
		"components": []any{map[string]any{"bom-ref": "qs", "name": "qs", "version": "6.11.0", "purl": qs}},
	}})
	path := func(service, pkg string) map[string]any {
		t.Helper()
		for _, x := range list(admin.do("GET", V+"/remedies", nil, http.StatusOK)["items"]) {
			if r := obj(x); r["service"] == service && r["package"] == pkg && r["kind"] == "library" {
				return obj(r["path"])
			}
		}
		t.Fatalf("rimedio di %s su %s non trovato", pkg, service)
		return nil
	}
	if p := path("orders-api", "github.com/go-jose/go-jose/v4"); p["kind"] != "transitive" || p["scope"] != "optional" ||
		len(list(p["via"])) != 1 || !strings.Contains(list(p["via"])[0].(string), "go-oidc") {
		t.Fatalf("percorso transitivo: %s", jsonString(p))
	}
	if p := path("shop-web", "qs"); p["kind"] != "unknown" || p["reason"] != "no_graph" {
		t.Fatalf("SBOM senza dipendenze: %s", jsonString(p))
	}
	if p := path("legacy", "qs"); p["kind"] != "unknown" || p["reason"] != "no_sbom" {
		t.Fatalf("senza SBOM: %s", jsonString(p))
	}
	// Anche nel dettaglio della vulnerabilità.
	if det := admin.do("GET", V+"/items/"+jid, nil, http.StatusOK); obj(det["path"])["kind"] != "transitive" {
		t.Fatalf("percorso nel dettaglio: %s", jsonString(det["path"]))
	}
	// Una dipendenza diretta: lo SBOM con qs dichiarata dalla radice.
	push("sboms", map[string]any{"service": web, "version": "1.0.0", "format": "cyclonedx", "document": map[string]any{
		"bomFormat": "CycloneDX", "specVersion": "1.5",
		"metadata":     map[string]any{"component": map[string]any{"bom-ref": "root", "name": "shop-web"}},
		"components":   []any{map[string]any{"bom-ref": "qs", "name": "qs", "version": "6.11.0", "purl": qs}},
		"dependencies": []any{map[string]any{"ref": "root", "dependsOn": []any{"qs"}}},
	}})
	if p := path("shop-web", "qs"); p["kind"] != "direct" {
		t.Fatalf("dipendenza diretta (stesso SBOM rimandato con le dipendenze): %s", jsonString(p))
	}
}
