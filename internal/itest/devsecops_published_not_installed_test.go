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

// Pubblicato e installato sono due fatti diversi: una versione pubblicata senza ambiente non è un
// deploy. L'applicazione mai installata non risulta in produzione ma le sue vulnerabilità si seguono
// sull'ultima versione pubblicata; quella installata in due ambienti li mostra entrambi.
func TestPublishedIsNotInstalled(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "pub-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Pubblicato", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dso := devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Risk: risk.Register(eng, ap), Devsecops: dso, Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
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

	for code, name := range map[string]string{"PM": "Gestore", "RG": "Cabina"} {
		a := admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": name, "code": code}, http.StatusCreated)
		if a["state"] != nil && a["state"] != "Attiva" {
			t.Fatalf("un'applicazione nuova è attiva, non in produzione: %v", a["state"])
		}
	}
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) map[string]any {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		return obj(bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)["result"])
	}
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, -n).Format(time.RFC3339) }
	scan := func(svc map[string]any, version string, ids ...string) {
		vs := []any{}
		for _, id := range ids {
			vs = append(vs, map[string]any{"id": id, "severity": "critical", "package": "lib-" + id, "version": "1.0.0", "fixed_in": "2.0.0", "layer": "app"})
		}
		push("vuln-reports", map[string]any{"service": svc, "version": version, "scanner": "grype", "scanned_at": time.Now().UTC().Format(time.RFC3339Nano), "vulnerabilities": vs})
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := d.Owner.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	matrix := func() (map[string]map[string]any, map[string]any) {
		m := admin.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)
		out := map[string]map[string]any{}
		for _, a := range list(m["apps"]) {
			for _, s := range list(obj(a)["services"]) {
				out[obj(s)["name"].(string)] = obj(s)
			}
		}
		return out, m
	}
	rows := func(q string) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, r := range list(admin.do("GET", "/api/v1/devsecops/releases"+q, nil, http.StatusOK)["items"]) {
			out[obj(r)["service"].(string)+"@"+obj(r)["version"].(string)+"@"+obj(r)["environment"].(string)] = obj(r)
		}
		return out
	}
	openCVEs := func(service string) string {
		var s string
		if err := d.Owner.QueryRow(ctx, `select coalesce(string_agg(f.cve, ',' order by f.cve), '') from findings f join services s on s.tenant_id = f.tenant_id and s.id = f.service_id
			where s.tenant_id = $1 and s.name = $2 and f.status = 'open'`, ten.TenantID, service).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// --- Mai installata: pubblicata e basta.
	pm := map[string]any{"name": "gestore", "application": "PM"}
	rc := push("releases", map[string]any{"service": pm, "version": "0.1.0-poc", "release_url": "https://git.example/acme/gestore/releases/tag/v0.1.0-poc", "at": day(20)})
	if rc["environment"] != nil || rc["production"] != nil {
		t.Fatalf("senza ambiente non è in produzione: %v", rc)
	}
	scan(pm, "0.1.0-poc", "CVE-2026-1001", "CVE-2026-1002")
	if n := count("select count(*) from deployments where tenant_id = $1", ten.TenantID); n != 0 {
		t.Fatalf("una pubblicazione non crea deploy: %d", n)
	}
	if n := count("select count(*) from environments where tenant_id = $1", ten.TenantID); n != 0 {
		t.Fatalf("una pubblicazione non crea ambienti: %d", n)
	}
	svcs, m := matrix()
	p := obj(svcs["gestore"]["published"])
	if len(obj(svcs["gestore"]["cells"])) != 0 || p["version"] != "0.1.0-poc" || num(p["critical"]) != 2 || m["has_published"] != true {
		t.Fatalf("matrice della mai installata: %v", svcs["gestore"])
	}
	if r := rows("")["gestore@0.1.0-poc@"]; r["status"] != "published" || r["production"] != false || len(list(r["running_in"])) != 0 {
		t.Fatalf("elenco: %v", r)
	}
	if len(rows("?status=production")) != 0 || len(rows("?status=published")) != 1 {
		t.Fatal("filtro per stato delle versioni pubblicate")
	}
	// La versione nuova chiude ciò che corregge, anche senza produzione.
	push("releases", map[string]any{"service": pm, "version": "0.2.0", "at": day(1)})
	scan(pm, "0.2.0", "CVE-2026-1002")
	if got := openCVEs("gestore"); got != "CVE-2026-1002" {
		t.Fatalf("vulnerabilità sull'ultima pubblicata: %s", got)
	}

	// --- Installata in due ambienti, dichiarati dai deploy.
	rg := map[string]any{"name": "cabina", "application": "RG"}
	push("releases", map[string]any{"service": rg, "version": "1.0.0", "at": day(10)})
	push("deployments", map[string]any{"service": rg, "version": "1.0.0", "environment": "demo", "status": "succeeded", "at": day(5)})
	push("deployments", map[string]any{"service": rg, "version": "1.0.0", "environment": "prod", "status": "succeeded", "at": day(4)})
	svcs, _ = matrix()
	if c := obj(svcs["cabina"]["cells"]); len(c) != 2 || obj(c["prod"])["version"] != "1.0.0" || obj(c["demo"])["version"] != "1.0.0" || svcs["cabina"]["published"] != nil {
		t.Fatalf("due installazioni: %v", svcs["cabina"])
	}
	r := rows("")["cabina@1.0.0@"]
	if r["status"] != "production" || len(list(r["running_in"])) != 2 {
		t.Fatalf("la versione pubblicata gira in demo e prod: %v", r)
	}
	if len(rows("?environment=demo")) != 1 {
		t.Fatal("il filtro per ambiente trova la versione pubblicata che ci gira")
	}
	det := admin.do("GET", "/api/v1/devsecops/releases/"+r["id"].(string), nil, http.StatusOK)
	if len(list(det["arrived"])) != 2 {
		t.Fatalf("dove è arrivata: %v", det["arrived"])
	}

	// --- La stessa versione che poi dichiara l'ambiente prende la riga della pubblicata; rileggere la
	// pubblicazione non la riporta indietro e non ne crea un'altra.
	push("releases", map[string]any{"service": pm, "version": "0.2.0", "environment": "prod", "at": day(0)})
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1", "service": pm, "version": "0.2.0", "at": day(1)}, http.StatusOK)
	if n := count(`select count(*) from releases r join services s on s.tenant_id = r.tenant_id and s.id = r.service_id
		where s.tenant_id = $1 and s.name = 'gestore' and r.version = '0.2.0'`, ten.TenantID); n != 1 {
		t.Fatalf("una riga per versione: %d", n)
	}
	if rows("")["gestore@0.2.0@prod"]["status"] != "production" {
		t.Fatalf("installata in prod: %v", rows(""))
	}

	if err := dso.RealignUndeployed(ctx, d); err != nil {
		t.Fatal(err)
	}
}
