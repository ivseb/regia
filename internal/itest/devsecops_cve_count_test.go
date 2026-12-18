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

// La stessa CVE in più pacchetti dello stesso servizio conta una volta, ovunque allo stesso modo: ambienti, cruscotto,
// confronto tra versioni, interventi e gate. L'elenco resta una riga per pacchetto.
func TestVulnerabilitaContateUnaVolta(t *testing.T) {
	d := needDB(t)
	slug := "conta-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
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

	n := func(m map[string]any, k string) int { f, _ := m[k].(float64); return int(f) }
	want := func(where string, m map[string]any, crit, high int) {
		t.Helper()
		if n(m, "critical") != crit || n(m, "high") != high {
			t.Errorf("%s: %d critiche e %d alte, attese %d e %d", where, n(m, "critical"), n(m, "high"), crit, high)
		}
	}
	l := admin.do("GET", "/api/v1/devsecops/vuln/items?origin=all", nil, http.StatusOK)
	if n(l, "total") != 6 || n(l, "distinct") != 3 {
		t.Errorf("elenco: %v righe e %v vulnerabilità, attese 6 e 3", l["total"], l["distinct"])
	}
	iv := admin.do("GET", "/api/v1/devsecops/interventions", nil, http.StatusOK)
	sum := 0
	for _, x := range list(iv["items"]) {
		sum += n(obj(x), "distinct")
	}
	if sum != 3 {
		t.Errorf("interventi: %d vulnerabilità in totale, attese 3: %s", sum, jsonString(iv))
	}
	for _, x := range list(admin.do("GET", "/api/v1/devsecops/dashboard", nil, http.StatusOK)["installs"]) {
		if i := obj(x); i["environment"] == "prod" {
			want("cruscotto", obj(i["today"]), 2, 1)
		}
	}
	found := false
	for _, a := range list(admin.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)["apps"]) {
		for _, s := range list(obj(a)["services"]) {
			for env, c := range obj(obj(s)["cells"]) {
				if env == "prod" {
					found = true
					want("ambienti", obj(c), 2, 1)
				}
			}
		}
	}
	if !found {
		t.Error("ambienti: manca la produzione")
	}
	// Il gate: con una correzione ci sono la prima (critica) e la seconda (come alta). Due tollerate: passa.
	rules := func(max int) {
		admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24, "rules": []any{map[string]any{
			"kind": "vulnerabilities", "enabled": true, "level": "block", "params": map[string]any{"severity": "high", "only_fixable": true, "max": max, "require_report": true}}}}, http.StatusOK)
	}
	ask := map[string]any{"format": "regia.devsecops/v1", "application": "BOT", "environment": "prod", "version": "1.0.0"}
	rules(1)
	if g := bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/gate", ask, http.StatusConflict); !strings.Contains(jsonString(g), "2 CVE critiche o alte") {
		t.Errorf("gate: %s", jsonString(g))
	}
	rules(2)
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/gate", ask, http.StatusOK)
}
