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

// Ambienti e rami: un alias porta i deploy con un altro nome nello stesso ambiente; un ambiente
// da ignorare esce dalla matrice; un'analisi che dice l'ambiente fa da dichiarazione se Regia non
// ha mai visto deploy lì; nella matrice solo i rami duraturi; «cosa porta la promozione» tra un
// ambiente e il successivo; sulla vulnerabilità la PR del robot che la chiude.
func TestDevsecopsEnvironmentsAndBranches(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "rami-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Rami", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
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

	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini"}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;pubblici;Ordini;Commercio elettronico\n"}, http.StatusOK)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	orders := map[string]any{"name": "orders-api", "application": "ORD"}
	stock := map[string]any{"name": "stock-api", "application": "ORD"}
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, -n).Format(time.RFC3339) }
	push("releases", map[string]any{"service": orders, "version": "1.0.0", "environment": "prod", "at": day(20)})
	push("deployments", map[string]any{"service": orders, "version": "1.1.0", "environment": "pre", "status": "succeeded", "at": day(3)})
	push("deployments", map[string]any{"service": orders, "version": "docs-7", "environment": "github-pages", "status": "succeeded", "at": day(2)})

	envs := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, e := range list(admin.do("GET", "/api/v1/devsecops/config", nil, http.StatusOK)["environments"]) {
			out[obj(e)["name"].(string)] = obj(e)
		}
		return out
	}
	e := envs()
	if e["prod"]["kind"] != "production" || e["pre"]["kind"] != "preproduction" || e["github-pages"]["kind"] != "" || e["github-pages"]["ignored"] != false {
		t.Fatalf("tipi proposti: %s", jsonString(e))
	}

	// Alias e «da ignorare».
	admin.do("PATCH", "/api/v1/devsecops/environments/"+e["prod"]["id"].(string), map[string]any{"aliases": []string{"Production", "pre"}}, http.StatusUnprocessableEntity)
	admin.do("PATCH", "/api/v1/devsecops/environments/"+e["prod"]["id"].(string), map[string]any{"aliases": []string{"Production"}}, http.StatusNoContent)
	admin.do("PATCH", "/api/v1/devsecops/environments/"+e["github-pages"]["id"].(string), map[string]any{"ignored": true}, http.StatusNoContent)
	admin.do("PATCH", "/api/v1/devsecops/environments/"+e["pre"]["id"].(string), map[string]any{"kind": "collaudo"}, http.StatusUnprocessableEntity)
	push("deployments", map[string]any{"service": orders, "version": "1.0.0", "environment": "PRODUCTION", "status": "succeeded", "at": day(1)})
	if e = envs(); len(e) != 3 || jsonString(e["prod"]["aliases"]) != `["production"]` || e["github-pages"]["ignored"] != true {
		t.Fatalf("dopo alias e ignorato: %s", jsonString(e))
	}

	// Un'analisi che dice l'ambiente: stock-api non ha deploy in prod, l'analisi lo dichiara.
	v := func(id, sev, pkg, ver, fix string) map[string]any {
		return map[string]any{"id": id, "severity": sev, "package": pkg, "version": ver, "fixed_in": fix, "layer": "app"}
	}
	report := func(svc map[string]any, version, env, branch string, vs ...any) {
		push("vuln-reports", map[string]any{"service": svc, "version": version, "environment": env, "branch": branch, "scanner": "grype",
			"scanned_at": time.Now().UTC().Format(time.RFC3339), "vulnerabilities": vs})
	}
	report(stock, "3.0.0", "production", "", v("CVE-2026-71009", "high", "express", "4.18.0", "4.19.2"))
	// Un'analisi di prod per orders-api, che lì ha già deploy: non cambia la versione che gira.
	report(orders, "0.9.0", "prod", "")

	const cveKept, cveFixed, cveNew = "CVE-2026-71001", "CVE-2026-71002", "CVE-2026-71003"
	report(orders, "1.0.0", "", "", v(cveKept, "critical", "lodash", "4.17.20", "4.17.21"), v(cveFixed, "high", "minimist", "1.2.5", "1.2.6"))
	report(orders, "1.1.0", "", "", v(cveKept, "critical", "lodash", "4.17.20", "4.17.21"), v(cveNew, "critical", "axios", "1.6.0", "1.6.8"))
	report(orders, "1.2.0-dev.4", "", "develop", v(cveNew, "critical", "axios", "1.6.0", "1.6.8"))
	report(orders, "1.2.0-feat.1", "", "feature/carrello", v(cveNew, "critical", "axios", "1.6.0", "1.6.8"))
	comp := func(name, ver string) map[string]any {
		return map[string]any{"type": "library", "name": name, "version": ver, "purl": "pkg:npm/" + name + "@" + ver}
	}
	sbom := func(version string, cs ...any) {
		push("sboms", map[string]any{"service": orders, "version": version, "document": map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5", "components": cs}})
	}
	sbom("1.0.0", comp("lodash", "4.17.20"), comp("minimist", "1.2.5"), comp("express", "4.19.2"))
	sbom("1.1.0", comp("lodash", "4.17.20"), comp("axios", "1.6.0"), comp("express", "4.21.0"))

	m := admin.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)
	var names []string
	for _, c := range list(m["envs"]) {
		names = append(names, obj(c)["name"].(string))
	}
	if strings.Join(names, ",") != "pre,prod" {
		t.Fatalf("ambienti della matrice (github-pages ignorato): %s", jsonString(m["envs"]))
	}
	svc := map[string]map[string]any{}
	for _, s := range list(obj(list(m["apps"])[0])["services"]) {
		svc[obj(s)["name"].(string)] = obj(s)
	}
	if c := obj(obj(svc["stock-api"]["cells"])["prod"]); c["version"] != "3.0.0" || c["analyzed"] != true {
		t.Fatalf("stock-api dichiarato dall'analisi: %s", jsonString(c))
	}
	if c := obj(obj(svc["orders-api"]["cells"])["prod"]); c["version"] != "1.0.0" {
		t.Fatalf("un'analisi non sposta la versione che gira: %s", jsonString(c))
	}
	branches := func() string {
		m := admin.do("GET", "/api/v1/devsecops/env-matrix?q=orders", nil, http.StatusOK)
		var out []string
		for _, s := range list(obj(list(m["apps"])[0])["services"]) {
			for _, b := range list(obj(s)["branches"]) {
				out = append(out, obj(b)["branch"].(string))
			}
		}
		return strings.Join(out, ",")
	}
	if got := branches(); got != "develop" {
		t.Fatalf("solo i rami duraturi: %s", got)
	}
	if b := admin.do("GET", "/api/v1/devsecops/config/branches", nil, http.StatusOK); b["default"] != true {
		t.Fatalf("rami predefiniti: %s", jsonString(b))
	}
	admin.do("PUT", "/api/v1/devsecops/config/branches", map[string]any{"durable_branches": []string{"[bad"}}, http.StatusUnprocessableEntity)
	admin.do("PUT", "/api/v1/devsecops/config/branches", map[string]any{"durable_branches": []string{"refs/heads/feature/*"}}, http.StatusOK)
	if got := branches(); got != "feature/carrello" {
		t.Fatalf("rami duraturi dopo la modifica: %s", got)
	}

	// Cosa porta la promozione pre → prod (1.1.0 sostituisce 1.0.0).
	p := list(admin.do("GET", "/api/v1/devsecops/promotion?application="+obj(list(m["apps"])[0])["id"].(string), nil, http.StatusOK)["items"])
	if len(p) != 1 {
		t.Fatalf("promozioni: %s", jsonString(p))
	}
	pr := obj(p[0])
	cves := func(v any) string {
		var out []string
		for _, c := range list(v) {
			out = append(out, obj(c)["cve"].(string))
		}
		return strings.Join(out, ",")
	}
	if obj(pr["from"])["name"] != "pre" || obj(pr["to"])["name"] != "prod" || pr["from_version"] != "1.1.0" || pr["to_version"] != "1.0.0" ||
		pr["analyzed"] != true || cves(pr["fixed"]) != cveFixed || cves(pr["introduced"]) != cveNew {
		t.Fatalf("promozione: %s", jsonString(pr))
	}
	if pr["sbom"] != true || jsonString(pr["added"]) != `[{"name":"axios","version":"1.6.0"}]` || jsonString(pr["removed"]) != `[{"name":"minimist","version":"1.2.5"}]` ||
		jsonString(pr["changed"]) != `[{"from":"4.19.2","name":"express","version":"4.21.0"}]` {
		t.Fatalf("componenti della promozione: %s", jsonString(pr))
	}

	// La PR del robot che aggiorna lodash compare sulla vulnerabilità.
	push("dependency-updates", map[string]any{"service": orders, "engine": "renovate", "updates": []any{
		map[string]any{"ref": "renovate/lodash-4.x", "title": "Update dependency lodash to v4.17.21", "update_type": "patch", "url": "https://git.example.org/pr/7",
			"opened_at": day(1), "packages": []any{map[string]any{"name": "lodash", "from": "4.17.20", "to": "4.17.21"}}},
	}})
	found := false
	for _, it := range list(admin.do("GET", "/api/v1/devsecops/vuln/items?limit=50&env=*", nil, http.StatusOK)["items"]) {
		o := obj(it)
		switch o["package"] {
		case "lodash":
			if u := list(o["updates"]); len(u) == 1 && obj(u[0])["to"] == "4.17.21" && obj(u[0])["ref"] == "renovate/lodash-4.x" {
				found = true
			}
		default:
			if o["updates"] != nil {
				t.Fatalf("PR su un altro pacchetto: %s", jsonString(o))
			}
		}
	}
	if !found {
		t.Fatal("la PR che chiude la vulnerabilità di lodash non compare")
	}
}
