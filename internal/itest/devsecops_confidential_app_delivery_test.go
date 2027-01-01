//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// confDelivery raccoglie ciò che la prova semina per l'applicazione «Magazzino» (codice MAG).
type confDelivery struct {
	appID, svcID, relID string
	decisionID          string
	overrideID          string
	installationID      string
	opsID               string
	assetKey, appKey    string
	changeElement       string
}

// confDeliveryMarkers sono i segni dell'applicazione riservata: nome, servizio, versione, change.
var confDeliveryMarkers = []string{"Magazzino", "mag-zeta-api", "9.41.7", "CHG-9417"}

const confDeliveryFormat = "regia.devsecops/v1"

// confDeliverySeed semina servizio, rilascio, installazione, decisione del cancello, override e una richiesta
// operativa per MAG, più un servizio di un'applicazione normale che deve restare sempre visibile.
func confDeliverySeed(t *testing.T, e *dsoReleaseRegressionEnv) *confDelivery {
	t.Helper()
	a := e.a
	d := &confDelivery{assetKey: a.assetKey}
	svc := map[string]any{"name": "mag-zeta-api", "repository": "shop/mag-zeta-api", "application": "MAG"}
	at := "2026-11-20T08:00:00Z"
	push := func(path string, body map[string]any) {
		body["format"] = confDeliveryFormat
		if res := a.writeCli.doRaw("POST", path, body); res.status >= 300 {
			t.Fatalf("invio %s: stato %d %s", path, res.status, res.body)
		}
	}
	push("/api/v1/devsecops/services", map[string]any{"name": "mag-zeta-api", "repository": "shop/mag-zeta-api", "application": "MAG"})
	push("/api/v1/devsecops/services", map[string]any{"name": "web-api", "repository": "shop/web-api", "application": a.appCode})
	push("/api/v1/devsecops/releases", map[string]any{"service": svc, "version": "9.41.7", "environment": "prod", "change_number": "CHG-9417", "at": at})
	push("/api/v1/devsecops/deployments", map[string]any{"service": svc, "version": "9.41.7", "environment": "prod", "status": "succeeded", "at": at, "external_ref": "d941"})
	// Un ambiente senza regole: il pannello del change mostra comunque la riga con l'applicazione.
	push("/api/v1/devsecops/deployments", map[string]any{"service": svc, "version": "9.41.7", "environment": "dev", "status": "succeeded", "at": at, "change_number": "CHG-9417", "external_ref": "d940"})
	for _, it := range a.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["code"] == "MAG" {
			d.appID, d.appKey = m["id"].(string), m["key"].(string)
		}
	}
	e.gateReady(a)
	d.decisionID = a.gateCli.do("POST", "/api/v1/devsecops/gate", map[string]any{"format": confDeliveryFormat, "application": "MAG", "environment": "prod", "version": "9.52.0"}, http.StatusConflict)["decision_id"].(string)
	d.overrideID = a.ed.do("POST", "/api/v1/devsecops/gate/overrides", map[string]any{"decision": d.decisionID, "reason": "Correzione urgente", "hours": 12}, http.StatusCreated)["id"].(string)
	one := func(q string) string {
		var s string
		if err := e.d.Owner.QueryRow(context.Background(), q, a.tenantID).Scan(&s); err != nil {
			t.Fatal(q, err)
		}
		return s
	}
	d.svcID = one("select id::text from services where tenant_id = $1 and name = 'mag-zeta-api'")
	d.relID = one("select id::text from releases where tenant_id = $1 and version = '9.41.7' limit 1")
	d.installationID = one("select id::text from installations where tenant_id = $1 and service_id::text = '" + d.svcID + "' limit 1")
	// Una richiesta operativa storica: il suo arrivo dal motore non serve, basta la riga che l'elenco legge.
	d.changeElement = one("select element_id::text from changes where tenant_id = $1 and number = 'CHG-9417'")
	d.opsID = one(`insert into ops_requests (tenant_id, number, kind, service_id, application_element_id, params_key, status, created_at, updated_at)
		select $1, 1, 'rescan', '` + d.svcID + `', '` + d.appID + `', 'service=` + d.svcID + `;', 'succeeded', now(), now() returning id::text`)
	return d
}

// confDeliveryHide rende riservata l'applicazione con il solo release manager fra i membri.
func confDeliveryHide(e *dsoReleaseRegressionEnv, d *confDelivery) {
	e.a.admin.do("PUT", "/api/v1/elements/"+d.appID+"/confidential", map[string]any{"on": true, "members": []string{e.a.rm.member}}, http.StatusOK)
	e.a.dso.do("GET", "/api/v1/elements/"+d.appID, nil, http.StatusNotFound)
}

// confDeliveryReads sono le letture della zona consegna: per chi non vede l'applicazione non devono mostrarne traccia.
func confDeliveryReads(d *confDelivery) []string {
	return []string{
		"/api/v1/devsecops/config", "/api/v1/devsecops/config?section=services", "/api/v1/devsecops/config?section=archived",
		"/api/v1/devsecops/config?section=changes", "/api/v1/devsecops/config/branches", "/api/v1/devsecops/overview",
		"/api/v1/devsecops/gate/config", "/api/v1/devsecops/gate/decisions", "/api/v1/devsecops/decisions",
		"/api/v1/devsecops/elements/" + d.assetKey + "/pipelines", "/api/v1/devsecops/pipelines", "/api/v1/devsecops/pipeline-checks",
		"/api/v1/devsecops/dashboard", "/api/v1/devsecops/development", "/api/v1/devsecops/development/updates",
		"/api/v1/devsecops/delivery-summary", "/api/v1/devsecops/dependency-updates", "/api/v1/devsecops/env-matrix",
		"/api/v1/devsecops/envs", "/api/v1/devsecops/installations", "/api/v1/devsecops/signals", "/api/v1/devsecops/dora",
		"/api/v1/devsecops/dora/settings", "/api/v1/devsecops/ops/catalog", "/api/v1/devsecops/ops/ready",
		"/api/v1/devsecops/ops/requests", "/api/v1/elements/" + d.assetKey + "/production",
		"/api/v1/devsecops/elements/" + d.changeElement + "/gate", "/api/v1/devsecops/elements/" + d.assetKey + "/context", "/api/v1/devsecops/elements/" + d.assetKey + "/sources",
	}
}

// confDeliveryNotFound sono le schede dell'applicazione riservata: per chi non la vede rispondono 404.
func confDeliveryNotFound(d *confDelivery) []string {
	return []string{
		"/api/v1/devsecops/elements/" + d.appKey + "/pipelines", "/api/v1/devsecops/elements/" + d.appKey + "/installations",
		"/api/v1/devsecops/elements/" + d.appKey + "/gate", "/api/v1/devsecops/elements/" + d.appKey + "/context",
		"/api/v1/devsecops/ops/requests/" + d.opsID,
	}
}

func confDeliveryNoTrace(t *testing.T, who string, u *user, d *confDelivery) {
	t.Helper()
	markers := append([]string{d.appID, d.svcID, d.relID}, confDeliveryMarkers...)
	for _, route := range confDeliveryReads(d) {
		res := u.doRaw("GET", route, nil)
		if res.status >= 500 {
			t.Errorf("%s GET %s: stato %d", who, route, res.status)
		}
		for _, m := range markers {
			// Il change in sé resta visibile: nel suo pannello conta solo ciò che dice dell'applicazione.
			if m == "CHG-9417" && strings.HasSuffix(route, d.changeElement+"/gate") {
				continue
			}
			if strings.Contains(res.body, m) {
				t.Errorf("%s GET %s mostra «%s»", who, route, m)
			}
		}
	}
	for _, route := range confDeliveryNotFound(d) {
		if res := u.doRaw("GET", route, nil); res.status != http.StatusNotFound && res.status != http.StatusForbidden {
			t.Errorf("%s GET %s: stato %d, atteso 404", who, route, res.status)
		}
	}
}

// confDeliveryWriteCase è una scrittura che ha per bersaglio qualcosa dell'applicazione riservata.
type confDeliveryWriteCase struct {
	name, method, path string
	who                *user
	body               map[string]any
	// want è la risposta di chi non vede l'applicazione: 404, o 422 quando l'applicazione è un dato della richiesta
	// e deve rispondere come una che non esiste.
	want int
}

func confDeliveryWrites(e *dsoReleaseRegressionEnv, d *confDelivery) []confDeliveryWriteCase {
	a := e.a
	return []confDeliveryWriteCase{
		{"archivia il servizio", "PATCH", "/api/v1/devsecops/services/" + d.svcID, a.dso, map[string]any{"archived": true, "note": "no"}, http.StatusNotFound},
		{"cambia l'applicazione del servizio", "PATCH", "/api/v1/devsecops/services/" + d.svcID, a.dso, map[string]any{"application": a.appCode}, http.StatusNotFound},
		{"associa un servizio visibile all'applicazione", "PATCH", "/api/v1/devsecops/services/" + confDeliveryWebService(e), a.dso, map[string]any{"application": "MAG"}, http.StatusUnprocessableEntity},
		{"dismette l'installazione", "PATCH", "/api/v1/devsecops/installations/" + d.installationID, a.dso, map[string]any{"retired": true, "reason": "no"}, http.StatusNotFound},
		{"dichiara un'installazione", "POST", "/api/v1/devsecops/installations", a.dso, map[string]any{"service": "mag-zeta-api", "environment": "prod", "version": "9.41.9"}, http.StatusUnprocessableEntity},
		{"chiede un'azione operativa", "POST", "/api/v1/devsecops/ops/requests", a.dso, map[string]any{"kind": "rescan", "service": "mag-zeta-api"}, http.StatusNotFound},
		{"chiede un override", "POST", "/api/v1/devsecops/gate/overrides", a.ed, map[string]any{"decision": d.decisionID, "reason": "Ancora urgente", "hours": 6}, http.StatusNotFound},
		{"ritira un override", "POST", "/api/v1/devsecops/gate/overrides/" + d.overrideID + "/revoke", a.dso, map[string]any{"reason": "no"}, http.StatusNotFound},
	}
}

// confDeliveryWebService dà l'identificativo del servizio dell'applicazione normale.
func confDeliveryWebService(e *dsoReleaseRegressionEnv) string {
	var id string
	if err := e.d.Owner.QueryRow(context.Background(), "select id::text from services where tenant_id = $1 and name = 'web-api'", e.a.tenantID).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

var confDeliveryTables = []string{"services", "installations", "releases", "deployments", "gate_decisions", "gate_overrides", "ops_requests", "changes", "audit_log"}

func TestConfidentialApplicationDelivery(t *testing.T) {
	e := dsoReleaseRegressionNew(t)
	a := e.a
	d := confDeliverySeed(t, e)
	confDeliveryHide(e, d)

	t.Run("letture senza traccia", func(t *testing.T) {
		e.retarget(t)
		confDeliveryNoTrace(t, "dso", a.dso, d)
		confDeliveryNoTrace(t, "viewer", a.viewer, d)
	})
	t.Run("scritture rifiutate senza toccare niente", func(t *testing.T) {
		e.retarget(t)
		for _, c := range confDeliveryWrites(e, d) {
			before := e.tableDump(a, confDeliveryTables...)
			c.who.doRaw(c.method, c.path, c.body).expect(t, c.want)
			if after := e.tableDump(a, confDeliveryTables...); after != before {
				t.Errorf("%s: i dati sono cambiati", c.name)
			}
		}
	})
	t.Run("gli invii delle pipeline continuano", func(t *testing.T) {
		e.retarget(t)
		confDeliveryPipelines(t, e, d)
	})
	t.Run("chi ha il permesso continua a vedere e a scrivere", func(t *testing.T) {
		e.retarget(t)
		confDeliveryMember(t, e, d)
	})
}

// confDeliveryMember: il release manager (membro) e l'amministratore leggono e scrivono come prima.
func confDeliveryMember(t *testing.T, e *dsoReleaseRegressionEnv, d *confDelivery) {
	t.Helper()
	a := e.a
	for who, u := range map[string]*user{"rm": a.rm, "admin": a.admin} {
		for _, route := range []string{"/api/v1/devsecops/config?section=services", "/api/v1/devsecops/overview", "/api/v1/devsecops/gate/decisions",
			"/api/v1/devsecops/ops/requests", "/api/v1/devsecops/installations", "/api/v1/devsecops/elements/" + d.assetKey + "/pipelines"} {
			if body := u.doRaw("GET", route, nil).body; !strings.Contains(body, "mag-zeta-api") && !strings.Contains(body, "Magazzino") {
				t.Errorf("%s GET %s non mostra più l'applicazione", who, route)
			}
		}
		u.do("GET", "/api/v1/devsecops/elements/"+d.appKey+"/pipelines", nil, http.StatusOK)
		u.do("GET", "/api/v1/devsecops/ops/requests/"+d.opsID, nil, http.StatusOK)
	}
	a.rm.do("PATCH", "/api/v1/devsecops/installations/"+d.installationID, map[string]any{"note": "Nodo principale"}, http.StatusOK)
	a.rm.do("POST", "/api/v1/devsecops/installations", map[string]any{"service": "mag-zeta-api", "environment": "prod", "version": "9.41.9"}, http.StatusCreated)
	a.admin.do("PATCH", "/api/v1/devsecops/services/"+d.svcID, map[string]any{"archived": true, "note": "ok"}, http.StatusOK)
	a.admin.do("POST", "/api/v1/devsecops/gate/overrides/"+d.overrideID+"/revoke", map[string]any{"reason": "Non serve più"}, http.StatusNoContent)
}

// confDeliveryPipelines: il token di una persona che non vede l'applicazione continua a inviare rilascio,
// esito dei controlli e deployment del suo servizio, e le righe vengono scritte come prima.
func confDeliveryPipelines(t *testing.T, e *dsoReleaseRegressionEnv, d *confDelivery) {
	t.Helper()
	a := e.a
	// Chi invia è una persona col solo ruolo «Pipeline»: non fa parte della riservatezza e non vede l'applicazione.
	email := "pipe@" + a.slug + ".test"
	if _, err := tenant.AddMember(context.Background(), e.d, tenant.MemberInput{TenantSlug: a.slug, Email: email, Name: "pipe", Password: testPassword, Roles: []string{"pipeline"}}); err != nil {
		t.Fatal(err)
	}
	pipe := login(t, e.base, email, testPassword)
	pipe.do("GET", "/api/v1/elements/"+d.appKey, nil, http.StatusNotFound)
	tok := pipe.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Invio", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	cli := &user{t: t, base: e.base, c: &http.Client{Transport: bearerTransport(tok)}}
	svc := map[string]any{"name": "mag-zeta-api", "repository": "shop/mag-zeta-api", "application": "MAG"}
	at := "2026-11-25T08:00:00Z"
	sends := []struct {
		table, path string
		body        map[string]any
	}{
		{"deployments", "/api/v1/devsecops/deployments", map[string]any{"service": svc, "version": "9.42.0", "environment": "prod", "status": "succeeded", "at": at, "external_ref": "d942"}},
		{"check_runs", "/api/v1/devsecops/check-runs", map[string]any{"service": svc, "commit": "abc942", "verdict": "passed", "at": at, "checks": []any{map[string]any{"name": "test", "mode": "block", "outcome": "passed"}}}},
		{"releases", "/api/v1/devsecops/releases", map[string]any{"service": svc, "version": "9.42.0", "environment": "prod", "at": at}},
	}
	for _, s := range sends {
		before := e.count(a, s.table)
		s.body["format"] = confDeliveryFormat
		if res := cli.doRaw("POST", s.path, s.body); res.status >= 300 {
			t.Errorf("invio %s: stato %d %s", s.path, res.status, res.body)
		}
		if after := e.count(a, s.table); after != before+1 {
			t.Errorf("invio %s: righe di %s da %d a %d, attesa una in più", s.path, s.table, before, after)
		}
	}
}
