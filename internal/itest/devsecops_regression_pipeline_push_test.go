//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Le rotte che una pipeline chiama con un token API (devsecops.write): servizi, esiti dei controlli,
// inventari, rilasci, deploy, SBOM, vulnerabilità, commit, rami, rilievi del codice e percorso.
// Per ciascuna si prova che con il token giusto il dato arriva, che senza credenziali, con un token
// revocato, con un token di sola lettura o con una persona che non ha il permesso non cambia nulla,
// e che il token di un'altra organizzazione non scrive nella prima nemmeno quando nomina lo stesso servizio.

type dsoPipelinePushCase struct {
	route string
	// body è un invio valido per l'organizzazione indicata.
	body func(x *dsoPipelineRegressionTenant) map[string]any
	// metric conta ciò che la rotta scrive: una query con $1 = organizzazione.
	metric string
	// allowed è lo stato con il token giusto; foreign quello che riceve il token dell'altra organizzazione.
	allowed, foreign int
}

func dsoPipelineCount(table string) string {
	return "select count(*) from " + table + " where tenant_id = $1"
}

func dsoPipelinePushCases() []dsoPipelinePushCase {
	svc := func(x *dsoPipelineRegressionTenant) map[string]any { return dsoPipelineRegressionService(x.app) }
	at := "2026-11-20T08:00:00Z"
	return []dsoPipelinePushCase{
		{route: "POST /api/v1/devsecops/services", metric: dsoPipelineCount("services"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"name": "payments-api", "repository": "shop/payments-api", "application": "PAG"}
			}},
		{route: "POST /api/v1/devsecops/pipeline-checks", metric: dsoPipelineCount("pipeline_checks"), allowed: http.StatusOK, foreign: http.StatusOK,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "environment": "prod", "version": "1.0.0"}
			}},
		{route: "POST /api/v1/devsecops/check-runs", metric: dsoPipelineCount("check_runs"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "commit": "abc123", "verdict": "passed", "at": at,
					"checks": []any{map[string]any{"name": "test", "mode": "block", "outcome": "passed"}}}
			}},
		{route: "POST /api/v1/devsecops/service-inventories", metric: dsoPipelineCount("services"), allowed: http.StatusOK, foreign: http.StatusOK,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"source": "cmdb", "services": []any{map[string]any{"name": "billing-api"}}}
			}},
		{route: "POST /api/v1/devsecops/releases", metric: dsoPipelineCount("releases"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "version": "1.0.0", "environment": "prod", "change_number": "CHG-100", "at": at}
			}},
		{route: "POST /api/v1/devsecops/deployments", metric: dsoPipelineCount("deployments"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "version": "1.0.0", "environment": "staging", "status": "succeeded", "at": at, "external_ref": "d1"}
			}},
		{route: "POST /api/v1/devsecops/sboms", metric: dsoPipelineCount("sboms"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "version": "1.0.0", "document": map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5", "components": []any{}}}
			}},
		{route: "POST /api/v1/devsecops/vuln-reports", metric: dsoPipelineCount("vuln_reports"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "version": "1.0.0", "scanner": "grype", "scanned_at": "2026-11-20T08:10:00Z",
					"vulnerabilities": []any{map[string]any{"id": "CVE-2026-7001", "severity": "high", "package": "lodash", "version": "4.17.20"}}}
			}},
		{route: "POST /api/v1/devsecops/commits", metric: dsoPipelineCount("element_commits"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "commits": []any{map[string]any{"service": svc(x), "sha": "abc123", "message": "Corregge " + x.appKey, "at": at}}}
			}},
		{route: "POST /api/v1/devsecops/branches", metric: dsoPipelineCount("branches"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "items": []any{map[string]any{"ref": "main", "kind": "branch", "state": "open", "default": true, "at": at}}}
			}},
		{route: "POST /api/v1/devsecops/external-services", metric: dsoPipelineCount("external_service_sightings"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "environment": "staging", "items": []any{map[string]any{"address": "login.example.com", "way": "call"}}}
			}},
		{route: "POST /api/v1/devsecops/findings", metric: dsoPipelineCount("code_scans"), allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "category": "secret", "branch": "main", "scanned_at": at,
					"findings": []any{map[string]any{"rule": "aws-key", "severity": "high"}}}
			}},
		{route: "POST /api/v1/devsecops/lifecycles",
			metric:  "select count(*) from services where tenant_id = $1 and stages is not null and stages::text not in ('[]', 'null')",
			allowed: http.StatusAccepted, foreign: http.StatusAccepted,
			body: func(x *dsoPipelineRegressionTenant) map[string]any {
				return map[string]any{"service": svc(x), "stages": []any{map[string]any{"name": "main", "kind": "branch", "ref": "main"}}}
			}},
	}
}

func (c dsoPipelinePushCase) path() string { return c.route[len("POST "):] }

func (c dsoPipelinePushCase) payload(x *dsoPipelineRegressionTenant) map[string]any {
	b := c.body(x)
	b["format"] = dsoPipelineFormat
	return b
}

func (w *dsoPipelineRegressionWorld) metric(tenantID, query string) int {
	w.t.Helper()
	var n int
	if err := w.d.Owner.QueryRow(context.Background(), query, tenantID).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// dsoPipelineSeedService registra orders-api come fa la pipeline, prima degli altri invii.
func (w *dsoPipelineRegressionWorld) seedService(x *dsoPipelineRegressionTenant) {
	w.t.Helper()
	body := dsoPipelineRegressionService(x.app)
	body["format"] = dsoPipelineFormat
	w.bearer(x.write).do("POST", "/api/v1/devsecops/services", body, http.StatusAccepted)
}

func TestRegressionDevSecOpsPipelinePushAllowed(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	w.seedService(w.a)
	ci := w.bearer(w.a.write)
	for _, c := range dsoPipelinePushCases() {
		t.Run(c.route, func(t *testing.T) {
			before := w.metric(w.a.id, c.metric)
			ci.doRaw("POST", c.path(), c.payload(w.a)).expect(t, c.allowed)
			if after := w.metric(w.a.id, c.metric); after <= before {
				t.Fatalf("l'invio non ha scritto nulla: %d righe prima, %d dopo", before, after)
			}
		})
	}
}

func TestRegressionDevSecOpsPipelinePushDenied(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	w.seedService(w.a)
	callers := []struct {
		name   string
		client *user
		want   int
	}{
		{"senza credenziali", w.anon(), http.StatusUnauthorized},
		{"token revocato", w.bearer(w.a.revoked), http.StatusUnauthorized},
		{"token di sola lettura", w.bearer(w.a.read), http.StatusForbidden},
		{"lettore", w.a.viewer, http.StatusForbidden},
		{"architetto", w.a.arch, http.StatusForbidden},
		{"sicurezza operativa", w.a.sec, http.StatusForbidden},
	}
	for _, c := range dsoPipelinePushCases() {
		t.Run(c.route, func(t *testing.T) {
			before := w.metric(w.a.id, c.metric)
			for _, who := range callers {
				who.client.doRaw("POST", c.path(), c.payload(w.a)).expect(t, who.want)
			}
			if after := w.metric(w.a.id, c.metric); after != before {
				t.Fatalf("un invio senza permesso ha scritto: %d righe prima, %d dopo", before, after)
			}
		})
	}
}

func TestRegressionDevSecOpsPipelinePushIsolated(t *testing.T) {
	w := newDsoPipelineRegressionWorld(t)
	w.seedService(w.a)
	other := w.bearer(w.b.write)
	for _, c := range dsoPipelinePushCases() {
		t.Run(c.route, func(t *testing.T) {
			beforeA, beforeB := w.metric(w.a.id, c.metric), w.metric(w.b.id, c.metric)
			// Il token dell'altra organizzazione nomina lo stesso servizio e la stessa applicazione della prima.
			other.doRaw("POST", c.path(), c.payload(w.a)).expect(t, c.foreign)
			if after := w.metric(w.a.id, c.metric); after != beforeA {
				t.Fatalf("il token dell'altra organizzazione ha scritto nella prima: %d righe prima, %d dopo", beforeA, after)
			}
			afterB := w.metric(w.b.id, c.metric)
			if c.foreign < 300 && afterB <= beforeB {
				t.Fatalf("l'invio accettato non è finito nell'organizzazione del token: %d righe prima, %d dopo", beforeB, afterB)
			}
			if c.foreign >= 300 && afterB != beforeB {
				t.Fatalf("l'invio respinto ha scritto nell'organizzazione del token: %d righe prima, %d dopo", beforeB, afterB)
			}
		})
	}
}
