//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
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

// Le installazioni (migrazione 0301): nascono col deploy, portano indirizzo, esposizione, change e
// approvazione, si dismettono con un motivo e tornano solo con un deploy successivo. Il change dichiarato
// dal deploy arriva alla certificazione anche se nessuno aveva pubblicato la versione.
func TestInstallazioni(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "ins-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Installazioni", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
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

	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Cabina", "code": "RG"}, http.StatusCreated)
	apps := list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"])
	app, _ := obj(apps[0])["key"].(string)
	tok, _ := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "ci", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(kind string, body map[string]any) map[string]any {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		body["service"] = map[string]any{"name": "cabina", "application": "RG"}
		return bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+kind, body, http.StatusAccepted)
	}
	ago := func(h int) string { return time.Now().Add(-time.Duration(h) * time.Hour).UTC().Format(time.RFC3339) }
	inst := func() map[string]map[string]any {
		t.Helper()
		out := map[string]map[string]any{}
		for _, x := range list(admin.do("GET", "/api/v1/devsecops/elements/"+app+"/installations", nil, http.StatusOK)["items"]) {
			out[obj(x)["environment"].(string)] = obj(x)
		}
		return out
	}
	runs := func(env string) string {
		t.Helper()
		m := admin.do("GET", "/api/v1/devsecops/env-matrix?application="+app, nil, http.StatusOK)
		for _, a := range list(m["apps"]) {
			for _, sv := range list(obj(a)["services"]) {
				v, _ := obj(obj(obj(sv)["cells"])[env])["version"].(string)
				return v
			}
		}
		return ""
	}

	// --- Il deploy porta indirizzo, change e approvazione; la versione mai pubblicata si registra.
	push("deployments", map[string]any{"version": "1.0.0", "environment": "prod", "status": "succeeded", "at": ago(50), "external_ref": "d1",
		"url": "https://cabina.example", "change_number": "CHG-9", "requested_by": "Anna", "approved_by": "Bruno", "approved_at": ago(51)})
	push("deployments", map[string]any{"version": "1.0.0", "environment": "prod", "status": "succeeded", "at": ago(50), "external_ref": "d1"}) // ripetuto senza change
	push("deployments", map[string]any{"version": "1.1.0", "environment": "staging", "status": "succeeded", "at": ago(40), "external_ref": "d2"})
	p := inst()["prod"]
	if p["version"] != "1.0.0" || p["url"] != "https://cabina.example" || p["change"] != "CHG-9" || p["approved_by"] != "Bruno" || p["requested_by"] != "Anna" {
		t.Fatalf("installazione in prod: %v", p)
	}
	cert := admin.do("GET", "/api/v1/devsecops/changes/CHG-9/certification", nil, http.StatusOK)
	if !strings.Contains(jsonText(cert), "1.0.0") {
		t.Fatalf("la certificazione non ha la versione arrivata col change: %v", cert)
	}

	// --- L'esposizione accorcia le scadenze; l'indirizzo dev'essere un link.
	push("vuln-reports", map[string]any{"version": "1.0.0", "scanner": "grype", "scanned_at": ago(30),
		"vulnerabilities": []any{map[string]any{"id": "CVE-2026-1", "severity": "critical", "package": "openssl", "version": "3.0.0"}}})
	days := func() int {
		t.Helper()
		var n int
		if err := d.Owner.QueryRow(ctx, "select coalesce(max(sla_days), 0) from findings where tenant_id = $1 and stage = 'open'", ten.TenantID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := days()
	pid := p["id"].(string)
	admin.do("PATCH", "/api/v1/devsecops/installations/"+pid, map[string]any{"url": "javascript:alert(1)"}, http.StatusUnprocessableEntity)
	admin.do("PATCH", "/api/v1/devsecops/installations/"+pid, map[string]any{"exposure": "internet", "note": "dietro il proxy"}, http.StatusOK)
	if after := days(); before == 0 || after >= before {
		t.Fatalf("esposta su Internet: scadenza da %d a %d giorni", before, after)
	}

	// --- Dismessa: serve il motivo; lì non gira più niente e la versione seguita diventa quella di staging.
	admin.do("PATCH", "/api/v1/devsecops/installations/"+pid, map[string]any{"retired": true}, http.StatusUnprocessableEntity)
	admin.do("PATCH", "/api/v1/devsecops/installations/"+pid, map[string]any{"retired": true, "reason": "server spento"}, http.StatusOK)
	if runs("prod") != "" || runs("staging") != "1.1.0" {
		t.Fatalf("dopo la dismissione: prod %q, staging %q", runs("prod"), runs("staging"))
	}
	if x := inst()["prod"]; x["retired_at"] == nil || x["retired_note"] != "server spento" {
		t.Fatalf("dismessa: %v", x)
	}
	// Rileggere il deploy vecchio non la riapre; uno nuovo sì.
	push("deployments", map[string]any{"version": "1.0.0", "environment": "prod", "status": "succeeded", "at": ago(50), "external_ref": "d1"})
	if runs("prod") != "" {
		t.Fatal("un deploy già visto ha riaperto l'installazione dismessa")
	}
	push("deployments", map[string]any{"version": "1.2.0", "environment": "prod", "status": "succeeded", "at": time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano), "external_ref": "d3"})
	if runs("prod") != "1.2.0" || inst()["prod"]["retired_at"] != nil {
		t.Fatalf("un deploy nuovo riattiva l'installazione: %v", inst()["prod"])
	}

	// --- A mano: dove gira qualcosa che nessuna pipeline installa.
	admin.do("POST", "/api/v1/devsecops/installations", map[string]any{"service": "cabina", "environment": "", "version": "1.0.0"}, http.StatusUnprocessableEntity)
	x := admin.do("POST", "/api/v1/devsecops/installations", map[string]any{"service": "cabina", "environment": "cliente", "version": "1.0.0", "exposure": "internal"}, http.StatusCreated)
	if x["source"] != "manual" || x["exposure"] != "internal" || runs("cliente") != "1.0.0" {
		t.Fatalf("dichiarata a mano: %v", x)
	}

	// --- L'elenco di tutta l'organizzazione, coi filtri; le dismesse solo a richiesta.
	all := func(c *user, query string) string {
		t.Helper()
		var out []string
		for _, x := range list(c.do("GET", "/api/v1/devsecops/installations?"+query, nil, http.StatusOK)["items"]) {
			out = append(out, obj(x)["service"].(string)+"@"+obj(x)["environment"].(string))
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/deployments", map[string]any{"format": "regia.devsecops/v1", "service": map[string]any{"name": "sciolto"},
		"version": "9.9.0", "environment": "staging", "status": "succeeded", "at": ago(3)}, http.StatusAccepted)
	admin.do("PATCH", "/api/v1/devsecops/installations/"+inst()["staging"]["id"].(string), map[string]any{"retired": true, "reason": "spento"}, http.StatusOK)
	for query, want := range map[string]string{
		"":                            "cabina@cliente cabina@prod sciolto@staging",
		"retired=1":                   "cabina@cliente cabina@prod cabina@staging sciolto@staging",
		"environment=PROD":            "cabina@prod",
		"exposure=internet":           "cabina@prod",
		"exposure=none":               "sciolto@staging",
		"q=CABINA.example":            "cabina@prod", // l'indirizzo
		"q=9.9":                       "sciolto@staging",
		"q=%25":                       "", // niente caratteri jolly
		"team=none&exposure=internal": "cabina@cliente",
		"origin=third_party":          "",
	} {
		if got := all(admin, query); got != want {
			t.Errorf("elenco con %q: %q, atteso %q", query, got, want)
		}
	}

	// --- Un'applicazione riservata non compare a chi non può vederla: né qui né nella matrice.
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "rita@" + slug + ".test", Name: "Rita", Password: testPassword, Roles: []string{"release_manager"}}); err != nil {
		t.Fatal(err)
	}
	rita := login(t, srv.URL, "rita@"+slug+".test", testPassword)
	if got := all(rita, ""); !strings.Contains(got, "cabina@prod") {
		t.Fatalf("prima della riservatezza: %q", got)
	}
	appID := obj(admin.do("GET", "/api/v1/elements/"+app, nil, http.StatusOK)["element"])["id"].(string)
	admin.do("PUT", "/api/v1/elements/"+appID+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)
	if got := all(rita, "retired=1"); got != "sciolto@staging" {
		t.Fatalf("riservata, elenco: %q", got)
	}
	if m := jsonText(rita.do("GET", "/api/v1/devsecops/env-matrix", nil, http.StatusOK)); strings.Contains(m, "Cabina") || strings.Contains(m, "cabina") {
		t.Fatalf("riservata, matrice: %s", m)
	}
	if got := all(admin, ""); !strings.Contains(got, "cabina@prod") {
		t.Fatalf("chi può vederla la vede ancora: %q", got)
	}
}

func jsonText(v any) string { b, _ := json.Marshal(v); return string(b) }
