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

// Ciò che si legge nei pannelli: una versione in prova da un ramo aperto non è un'anomalia, finché non va in produzione;
// la certificazione di un rilascio solo pianificato dice che cosa copre; chi usa l'inglese legge in inglese i motivi del
// gate (anche delle decisioni già registrate, che restano in italiano), le metriche e i controlli della politica.
func TestDevsecopsTweaks(t *testing.T) {
	d := needDB(t)
	slug := "rit-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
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

	// --- Una versione di prova esce da un ramo aperto e gira in staging: nessun avviso. In produzione sì.
	const c1, c2 = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222"
	push("branches", map[string]any{"items": []any{map[string]any{"ref": "main", "kind": "branch", "state": "open", "default": true, "commit": c1, "at": at(50)},
		map[string]any{"ref": "fix/carrello", "kind": "pull_request", "state": "open", "number": 7, "title": "Carrello", "target": "main", "commit": c2, "at": at(3)}}})
	push("releases", map[string]any{"version": "1.0.0", "commit": c1, "at": at(49)})
	// Il commit identifica il rilascio. Il deploy lo recupera dalla versione
	// e rifiuta i campi non previsti dal proprio contratto.
	bad := bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/deployments", map[string]any{
		"format": "regia.devsecops/v1", "service": map[string]any{"name": "bottega-api"},
		"environment": "prod", "version": "1.0.0", "commit": c1, "status": "succeeded", "at": at(48),
	}, http.StatusBadRequest)
	if bad["code"] != "request.invalid_json" {
		t.Fatalf("campo del rilascio nel deploy: %v", bad["code"])
	}
	push("deployments", map[string]any{"environment": "prod", "version": "1.0.0", "status": "succeeded", "source": "gitops", "external_ref": "p1", "at": at(48)})
	push("releases", map[string]any{"version": "1.0.1-rc.1", "commit": c2, "at": at(2)})
	attention := func() string {
		t.Helper()
		for _, s := range list(admin.do("GET", "/api/v1/devsecops/development", nil, http.StatusOK)["services"]) {
			for _, b := range list(obj(s)["branches"]) {
				if obj(b)["ref"] == "fix/carrello" {
					c, _ := obj(obj(b)["attention"])["code"].(string)
					return c
				}
			}
		}
		t.Fatal("ramo assente")
		return ""
	}
	if a := attention(); a != "unmerged" {
		t.Fatalf("pubblicata da un ramo e installata da nessuna parte: %q", a)
	}
	push("deployments", map[string]any{"environment": "staging", "version": "1.0.1-rc.1", "status": "succeeded", "source": "gitops", "external_ref": "s1", "at": at(1)})
	if a := attention(); a == "unmerged" || a == "hotfix" {
		t.Fatalf("in prova in staging non è un'anomalia: %q", a)
	}
	push("deployments", map[string]any{"environment": "prod", "version": "1.0.1-rc.1", "status": "succeeded", "source": "gitops", "external_ref": "p2", "at": at(0.5)})
	if a := attention(); a != "hotfix" {
		t.Fatalf("in produzione da un ramo non unito: %q", a)
	}

	// --- Certificare un rilascio solo pianificato: la riga dice che versione copre.
	admin.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "Bottega 2.0", "application": "BOT", "change": "CHG-9"}, http.StatusCreated)
	admin.do("POST", "/api/v1/devsecops/changes/CHG-9/certification", nil, http.StatusCreated)
	certs := list(admin.do("GET", "/api/v1/devsecops/release-board", nil, http.StatusOK)["certifications"])
	if len(certs) != 1 || jsonString(obj(certs[0])["components"]) != `[{"planned":true,"service":"Bottega","version":"Bottega 2.0"}]` {
		t.Fatalf("certificazione di un rilascio pianificato: %s", jsonString(certs))
	}

	// --- Il gate: la decisione si registra in italiano, chi legge in inglese la trova tradotta.
	rule := func(kind string, params map[string]any) map[string]any {
		return map[string]any{"kind": kind, "enabled": true, "level": "block", "params": params}
	}
	admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": true, "override_hours": 24, "rules": []any{
		rule("vulnerabilities", map[string]any{"severity": "high", "only_fixable": true, "max": 0, "require_report": true}),
		rule("change_approved", map[string]any{"phases": []string{"Valutazione"}, "require_change": true})}}, http.StatusOK)
	ask := map[string]any{"format": "regia.devsecops/v1", "application": "BOT", "environment": "prod", "version": "1.0.1-rc.1"}
	g := bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/gate", ask, http.StatusConflict)
	if g["summary"] != "Il rilascio è bloccato: 2 regole non soddisfatte." {
		t.Fatalf("gate in italiano: %v", g["summary"])
	}
	app := obj(list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"])[0])["key"].(string)
	def := admin.do("GET", "/api/v1/devsecops/policy", nil, http.StatusOK)
	admin.do("PUT", "/api/v1/devsecops/policy", map[string]any{"definition": def["definition"], "note": "prima"}, http.StatusOK)

	admin.do("PUT", "/api/v1/me/language", map[string]any{"locale": "en"}, http.StatusOK)
	panel := admin.do("GET", "/api/v1/devsecops/elements/"+app+"/gate", nil, http.StatusOK)
	for _, where := range []map[string]any{obj(obj(list(panel["cells"])[0])["outcome"]), obj(list(panel["decisions"])[0])} {
		r := list(where["reasons"])
		// La cella valuta la versione in esercizio col change del suo deploy (o la domanda della pipeline):
		// quale delle due conta poco qui, conta che i motivi arrivino tradotti.
		m1, _ := obj(r[1])["message"].(string)
		if len(r) != 2 || obj(r[0])["label"] != "Vulnerabilities" || !strings.HasPrefix(obj(r[0])["message"].(string), "No vulnerability report for ") ||
			obj(r[1])["label"] != "Authorized change" || !(strings.HasPrefix(m1, "No change given") || strings.HasPrefix(m1, "Change ")) {
			t.Fatalf("motivi in inglese: %s", jsonString(where))
		}
	}
	if s := obj(obj(list(panel["cells"])[0])["outcome"])["summary"]; s != "The release is blocked: 2 rules not met." {
		t.Fatalf("esito in inglese: %v", s)
	}
	if n := obj(admin.do("GET", "/api/v1/devsecops/overview", nil, http.StatusOK)["unassigned"])["name"]; n != "No asset" {
		t.Fatalf("gruppo dei servizi senza asset in inglese: %v", n)
	}
	dora := admin.do("GET", "/api/v1/devsecops/dora", nil, http.StatusOK)
	if ms := list(dora["metrics"]); len(ms) > 0 && obj(ms[0])["name"] != "Deployment frequency" {
		t.Fatalf("metriche in inglese: %s", jsonString(ms[0]))
	}
	gaps := list(admin.do("GET", "/api/v1/devsecops/adherence", nil, http.StatusOK)["gaps"])
	if len(gaps) == 0 || obj(gaps[0])["name"] != "Automated tests" {
		t.Fatalf("controlli in inglese: %s", jsonString(gaps))
	}
	// Chi non ha scelto una lingua ha quella del browser, nell'interfaccia e nei testi del server.
	admin.do("PUT", "/api/v1/me/language", map[string]any{"locale": ""}, http.StatusOK)
	admin.c.Transport = headerTransport{"Accept-Language", "en-GB,en;q=0.9"}
	if n := obj(list(admin.do("GET", "/api/v1/devsecops/adherence", nil, http.StatusOK)["gaps"])[0])["name"]; n != "Automated tests" {
		t.Fatalf("controlli con il browser in inglese: %v", n)
	}
	admin.c.Transport = nil
	admin.do("PUT", "/api/v1/me/language", map[string]any{"locale": "it"}, http.StatusOK)
	panel = admin.do("GET", "/api/v1/devsecops/elements/"+app+"/gate", nil, http.StatusOK)
	if r := list(obj(list(panel["decisions"])[0])["reasons"]); obj(r[0])["label"] != "Vulnerabilità" {
		t.Fatalf("la decisione registrata è cambiata: %s", jsonString(r))
	}
}
