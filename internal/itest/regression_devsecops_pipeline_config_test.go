//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Le rotte di configurazione e di lavoro sul DevSecOps chiamate da una persona: servizi, ambienti,
// change, installazioni, impostazioni, DORA, prodotti di terze parti, certificazione dei rilasci,
// incarichi sulle vulnerabilità e prove sugli artefatti. Ogni rotta si prova con chi può, con chi
// nella stessa organizzazione non può (e il dato resta com'era) e con una persona di un'altra
// organizzazione che usa gli identificativi della prima.

type dsoPipelineIDs struct {
	svc, svc2, env, installation, release, finding, proof string
	change, vendorA, vendorB                              string
	// act è un'azione del catalogo delle operazioni non ancora approvata, op una richiesta in corso.
	act, op string
}

// dsoPipelineConfigSeed prepara in un'organizzazione i dati su cui lavorano le rotte: servizi,
// rilascio con change, deploy, vulnerabilità, prodotti di terze parti e una prova API bloccante.
func (w *dsoPipelineRegressionWorld) seedConfig(x *dsoPipelineRegressionTenant) dsoPipelineIDs {
	w.t.Helper()
	ci := w.bearer(x.write)
	post := func(path string, body map[string]any, want int) map[string]any {
		body["format"] = dsoPipelineFormat
		return ci.do("POST", "/api/v1/devsecops/"+path, body, want)
	}
	orders := dsoPipelineRegressionService(x.app)
	payments := map[string]any{"name": "payments-api", "repository": "shop/payments-api", "application": "PAG"}
	post("services", map[string]any{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}, http.StatusAccepted)
	post("services", payments, http.StatusAccepted)
	at := "2026-11-20T08:00:00Z"
	post("releases", map[string]any{"service": orders, "version": "1.0.0", "environment": "prod", "change_number": "CHG-100", "at": at}, http.StatusAccepted)
	post("deployments", map[string]any{"service": orders, "version": "1.0.0", "environment": "staging", "status": "succeeded", "at": at, "external_ref": "d1"}, http.StatusAccepted)
	post("vuln-reports", map[string]any{"service": orders, "version": "1.0.0", "scanner": "grype", "scanned_at": "2026-11-20T08:10:00Z",
		"vulnerabilities": []any{map[string]any{"id": "CVE-2026-7001", "severity": "high", "package": "lodash", "version": "4.17.20"}}}, http.StatusAccepted)
	post("service-inventories", map[string]any{"source": "fornitori", "create_applications": true,
		"services": []any{map[string]any{"name": "vendor-a"}, map[string]any{"name": "vendor-b"}}}, http.StatusOK)

	var i dsoPipelineIDs
	i.change = "CHG-100"
	cfg := x.admin.do("GET", "/api/v1/devsecops/config", nil, http.StatusOK)
	for _, s := range cfg["services"].([]any) {
		m := s.(map[string]any)
		switch m["name"] {
		case "orders-api":
			i.svc = m["id"].(string)
		case "payments-api":
			i.svc2 = m["id"].(string)
		}
	}
	for _, e := range cfg["environments"].([]any) {
		if m := e.(map[string]any); m["name"] == "prod" {
			i.env = m["id"].(string)
		}
	}
	for _, it := range x.admin.do("GET", "/api/v1/devsecops/elements/"+x.appKey+"/installations", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["environment"] == "prod" {
			i.installation = m["id"].(string)
		}
	}
	cert := x.admin.do("GET", "/api/v1/devsecops/changes/CHG-100/certification", nil, http.StatusOK)
	i.release = cert["releases"].([]any)[0].(map[string]any)["id"].(string)
	i.finding = x.admin.do("GET", "/api/v1/devsecops/vuln/items?stage=all&limit=5", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["id"].(string)
	for _, it := range x.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		switch m := it.(map[string]any); m["name"] {
		case "vendor-a":
			i.vendorA = m["key"].(string)
		case "vendor-b":
			i.vendorB = m["key"].(string)
		}
	}
	spec := map[string]any{"info": map[string]string{"version": "1.0.0"}, "openapi": "3.1.0", "paths": map[string]any{}}
	i.proof = x.sec.do("POST", "/api/v1/devsecops/artifact-evidence", map[string]any{"service": i.svc, "version": "1.0.0", "kind": "api", "reference": "contract-7",
		"phase": "validation", "rule_version": "2", "specification": spec}, http.StatusCreated)["id"].(string)
	if i.svc == "" || i.svc2 == "" || i.env == "" || i.installation == "" || i.release == "" || i.finding == "" || i.vendorA == "" || i.vendorB == "" {
		w.t.Fatalf("dati di partenza incompleti: %+v", i)
	}
	return i
}

type dsoPipelineConfigCase struct {
	route string
	path  func(i dsoPipelineIDs) string
	body  func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) any
	// status è lo stato di una richiesta riuscita; foreign quello dell'altra organizzazione.
	status, foreign int
	// allowed sono i ruoli che riescono (il primo è quello delle prove); denied quelli che ricevono 403.
	allowed, denied []string
	// state legge ciò che la rotta scrive; mutates dice se una richiesta riuscita lo cambia.
	state   func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) string
	mutates bool
}

func (x *dsoPipelineRegressionTenant) role(name string) *user {
	switch name {
	case "admin":
		return x.admin
	case "dso":
		return x.dso
	case "arch":
		return x.arch
	case "viewer":
		return x.viewer
	case "sec":
		return x.sec
	case "rel":
		return x.rel
	}
	return x.lead
}

func (w *dsoPipelineRegressionWorld) str(query string, args ...any) string {
	w.t.Helper()
	var s string
	if err := w.d.Owner.QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		w.t.Fatal(err)
	}
	return s
}

// page rilegge una pagina come amministratore dell'organizzazione e la restituisce come testo.
func (x *dsoPipelineRegressionTenant) page(path string) string {
	return jsonString(x.admin.do("GET", path, nil, http.StatusOK))
}

func dsoPipelineStaticBody(b any) func(*dsoPipelineRegressionWorld, *dsoPipelineRegressionTenant, dsoPipelineIDs) any {
	return func(*dsoPipelineRegressionWorld, *dsoPipelineRegressionTenant, dsoPipelineIDs) any { return b }
}

func dsoPipelineConfigCases() []dsoPipelineConfigCase {
	const base = "/api/v1/devsecops/"
	same := func(p string) func(dsoPipelineIDs) string { return func(dsoPipelineIDs) string { return base + p } }
	conf := []string{"dso"}
	noConf := []string{"arch", "viewer", "sec", "rel", "lead"}
	auditCount := func(action string) func(*dsoPipelineRegressionWorld, *dsoPipelineRegressionTenant, dsoPipelineIDs) string {
		return func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
			return w.str("select count(*)::text from audit_log where tenant_id = $1 and action = $2", x.id, action)
		}
	}
	doraSettings := func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) any {
		s := x.admin.do("GET", base+"dora/settings", nil, http.StatusOK)
		s["fact_days"] = 45
		return s
	}
	return []dsoPipelineConfigCase{
		{route: "PATCH /api/v1/devsecops/services/{id}", path: func(i dsoPipelineIDs) string { return base + "services/" + i.svc2 },
			body: dsoPipelineStaticBody(map[string]any{"archived": true, "note": "servizio dismesso"}), status: http.StatusOK, foreign: http.StatusNotFound,
			allowed: conf, denied: noConf, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, _ *dsoPipelineRegressionTenant, i dsoPipelineIDs) string {
				return w.str("select (archived_at is not null)::text from services where id = $1", i.svc2)
			}},
		{route: "PUT /api/v1/devsecops/config/settings", path: same("config/settings"),
			body: dsoPipelineStaticBody(map[string]any{"production_envs": []string{"prod"}, "stale_days": 31}), status: http.StatusOK, foreign: http.StatusOK,
			allowed: conf, denied: noConf, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return w.str("select coalesce((select stale_days::text from devsecops_settings where tenant_id = $1), 'predefinite')", x.id)
			}},
		{route: "PATCH /api/v1/devsecops/environments/{id}", path: func(i dsoPipelineIDs) string { return base + "environments/" + i.env },
			body: dsoPipelineStaticBody(map[string]any{"ordinal": 77}), status: http.StatusNoContent, foreign: http.StatusNotFound,
			allowed: conf, denied: noConf, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, _ *dsoPipelineRegressionTenant, i dsoPipelineIDs) string {
				return w.str("select ordinal::text from environments where id = $1", i.env)
			}},
		{route: "PATCH /api/v1/devsecops/changes/{id}", path: func(i dsoPipelineIDs) string { return base + "changes/" + i.change },
			body: dsoPipelineStaticBody(map[string]any{"title": "Titolo corretto dal responsabile"}), status: http.StatusOK, foreign: http.StatusNotFound,
			allowed: conf, denied: noConf, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) string {
				return w.str("select coalesce(title, '') from changes where tenant_id = $1 and number = $2", x.id, i.change)
			}},
		{route: "PUT /api/v1/devsecops/config/branches", path: same("config/branches"),
			body: dsoPipelineStaticBody(map[string]any{"durable_branches": []string{"main", "trunk"}, "branch_days": 45}), status: http.StatusOK, foreign: http.StatusOK,
			allowed: conf, denied: noConf, mutates: true,
			state: func(_ *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return x.page(base + "config/branches")
			}},
		{route: "PUT /api/v1/devsecops/dora/settings", path: same("dora/settings"), body: doraSettings, status: http.StatusOK, foreign: http.StatusOK,
			allowed: conf, denied: noConf, mutates: true,
			state: func(_ *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return x.page(base + "dora/settings")
			}},
		{route: "POST /api/v1/devsecops/dora/preview", path: same("dora/preview"),
			body: func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) any {
				return map[string]any{"period": "month", "settings": doraSettings(w, x, i)}
			}, status: http.StatusOK, foreign: http.StatusOK, allowed: conf, denied: noConf,
			state: func(_ *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return x.page(base + "dora/settings")
			}},
		{route: "POST /api/v1/devsecops/dora/recompute", path: same("dora/recompute"), body: dsoPipelineStaticBody(map[string]any{}), status: http.StatusOK, foreign: http.StatusOK,
			allowed: conf, denied: noConf, mutates: true, state: auditCount("devsecops.dora_recompute")},
		{route: "POST /api/v1/devsecops/elements/{ref}/join", path: func(i dsoPipelineIDs) string { return base + "elements/" + i.vendorA + "/join" },
			body: func(_ *dsoPipelineRegressionWorld, _ *dsoPipelineRegressionTenant, i dsoPipelineIDs) any {
				return map[string]any{"applications": []string{i.vendorB}}
			}, status: http.StatusOK, foreign: http.StatusNotFound, allowed: conf, denied: noConf, mutates: true, state: auditCount("devsecops.application.join")},
		{route: "POST /api/v1/devsecops/installations", path: same("installations"),
			body: dsoPipelineStaticBody(map[string]any{"service": "orders-api", "environment": "cliente", "version": "1.0.0"}), status: http.StatusCreated, foreign: http.StatusUnprocessableEntity,
			allowed: []string{"rel", "dso"}, denied: []string{"arch", "viewer", "sec", "lead"}, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return w.str("select count(*)::text from installations where tenant_id = $1", x.id)
			}},
		{route: "PATCH /api/v1/devsecops/installations/{id}", path: func(i dsoPipelineIDs) string { return base + "installations/" + i.installation },
			body: dsoPipelineStaticBody(map[string]any{"note": "dietro il proxy"}), status: http.StatusOK, foreign: http.StatusNotFound,
			allowed: []string{"rel", "dso"}, denied: []string{"arch", "viewer", "sec", "lead"}, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, _ *dsoPipelineRegressionTenant, i dsoPipelineIDs) string {
				return w.str("select coalesce(note, '') from installations where id = $1", i.installation)
			}},
		{route: "POST /api/v1/devsecops/releases/{id}/certify", path: func(i dsoPipelineIDs) string { return base + "releases/" + i.release + "/certify" },
			body: dsoPipelineStaticBody(map[string]any{}), status: http.StatusCreated, foreign: http.StatusNotFound,
			allowed: []string{"rel", "dso"}, denied: []string{"arch", "viewer", "sec", "lead"}, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return w.str("select count(*)::text from release_certifications where tenant_id = $1", x.id)
			}},
		{route: "PUT /api/v1/devsecops/vuln/items/{id}/handoff", path: func(i dsoPipelineIDs) string { return base + "vuln/items/" + i.finding + "/handoff" },
			body: func(_ *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) any {
				return map[string]any{"owner": x.dso.member, "backup": x.sec.member, "next": "Concordare la finestra", "ticket": "SUP-001", "change": "EXT-101"}
			}, status: http.StatusNoContent, foreign: http.StatusNotFound, allowed: []string{"sec"}, denied: []string{"viewer"}, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return w.str("select count(*)::text from cve_handoffs where tenant_id = $1", x.id)
			}},
		{route: "POST /api/v1/devsecops/artifact-evidence", path: same("artifact-evidence"),
			body: func(_ *dsoPipelineRegressionWorld, _ *dsoPipelineRegressionTenant, i dsoPipelineIDs) any {
				return map[string]any{"service": i.svc, "version": "1.0.0", "kind": "test", "reference": "T-100", "source": "QA", "source_version": "1.0.0",
					"observed_at": time.Now().UTC().Add(-time.Hour), "outcome": "passed"}
			}, status: http.StatusCreated, foreign: http.StatusNotFound, allowed: []string{"sec", "dso"}, denied: []string{"arch", "viewer", "rel", "lead"}, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return w.str("select count(*)::text from artifact_proofs where tenant_id = $1", x.id)
			}},
		{route: "POST /api/v1/devsecops/artifact-evidence/exceptions", path: same("artifact-evidence/exceptions"),
			body: func(_ *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) any {
				return map[string]any{"proof": i.proof, "owner": x.lead.member, "reason": "Prototipo da rivedere", "until": time.Now().UTC().Add(time.Hour)}
			}, status: http.StatusCreated, foreign: http.StatusUnprocessableEntity, allowed: []string{"sec"}, denied: []string{"arch", "rel", "lead", "viewer"}, mutates: true,
			state: func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, _ dsoPipelineIDs) string {
				return w.str("select count(*)::text from artifact_api_exceptions where tenant_id = $1", x.id)
			}},
	}
}

func (c dsoPipelineConfigCase) method() string {
	m, _, _ := strings.Cut(c.route, " ")
	return m
}

func TestRegressionDevSecOpsPipelineConfigAllowed(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	dsoPipelineRunAllowed(t, w, dsoPipelineConfigCases(), w.seedConfig)
}

func TestRegressionDevSecOpsPipelineConfigDenied(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	dsoPipelineRunDenied(t, w, dsoPipelineConfigCases(), w.seedConfig)
}

func TestRegressionDevSecOpsPipelineConfigIsolated(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	dsoPipelineRunIsolated(t, w, dsoPipelineConfigCases(), w.seedConfig)
}

type dsoPipelineSeed func(x *dsoPipelineRegressionTenant) dsoPipelineIDs

// dsoPipelineRunAllowed prova ogni rotta con il primo dei ruoli che riescono e rilegge l'effetto.
func dsoPipelineRunAllowed(t *testing.T, w *dsoPipelineRegressionWorld, cases []dsoPipelineConfigCase, seed dsoPipelineSeed) {
	ids := seed(w.a)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			before := c.state(w, w.a, ids)
			w.a.role(c.allowed[0]).doRaw(c.method(), c.path(ids), c.body(w, w.a, ids)).expect(t, c.status)
			after := c.state(w, w.a, ids)
			if c.mutates && after == before {
				t.Fatalf("la richiesta riuscita non ha cambiato nulla: %s", before)
			}
			if !c.mutates && after != before {
				t.Fatalf("la richiesta non doveva cambiare nulla: prima %s, dopo %s", before, after)
			}
		})
	}
}

// dsoPipelineRunDenied prova che chi non ha il permesso (e chi non si è autenticato) non cambia nulla.
func dsoPipelineRunDenied(t *testing.T, w *dsoPipelineRegressionWorld, cases []dsoPipelineConfigCase, seed dsoPipelineSeed) {
	ids := seed(w.a)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			before := c.state(w, w.a, ids)
			for _, name := range c.denied {
				w.a.role(name).doRaw(c.method(), c.path(ids), c.body(w, w.a, ids)).expect(t, http.StatusForbidden)
			}
			w.anon().doRaw(c.method(), c.path(ids), c.body(w, w.a, ids)).expect(t, http.StatusUnauthorized)
			if after := c.state(w, w.a, ids); after != before {
				t.Fatalf("una richiesta senza permesso ha cambiato il dato: prima %s, dopo %s", before, after)
			}
		})
	}
}

// dsoPipelineRunIsolated: chi ha lo stesso ruolo nell'altra organizzazione usa gli identificativi della
// prima e non deve cambiarne il dato.
func dsoPipelineRunIsolated(t *testing.T, w *dsoPipelineRegressionWorld, cases []dsoPipelineConfigCase, seed dsoPipelineSeed) {
	ids := seed(w.a)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			before := c.state(w, w.a, ids)
			w.b.role(c.allowed[0]).doRaw(c.method(), c.path(ids), c.body(w, w.a, ids)).expect(t, c.foreign)
			if after := c.state(w, w.a, ids); after != before {
				t.Fatalf("una persona dell'altra organizzazione ha cambiato il dato della prima: prima %s, dopo %s", before, after)
			}
		})
	}
}
