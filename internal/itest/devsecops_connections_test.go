//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

const (
	connectionsPath = "/api/v1/devsecops/connections"
	keysPath        = "/api/v1/devsecops/pipeline-keys/"
	pushPath        = "/api/v1/devsecops/"
	// testNow è l'ora ferma del server di prova.
	testNow = "timestamptz '2026-12-01 08:00:00+00'"
)

// TestApplicationConnections segue un'applicazione da quando chi ne risponde crea la chiave della sua pipeline a quando
// smette di mandare dati e qualcuno se ne accorge.
func TestApplicationConnections(t *testing.T) {
	p := newPostureEnv(t)
	lead := p.e.a.outsider.member
	p.exec(t, "update members set member_type = 'standard' where tenant_id = $1 and id = '"+lead+"'")
	p.exec(t, "with r as (insert into roles (tenant_id, key, name, permissions) values ($1, 'squad_reader', 'Legge gli elementi', '{element.read}') returning id) insert into role_assignments (tenant_id, role_id, member_id) select $1, r.id, '"+lead+"' from r")
	for _, s := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"chi crea la chiave", p.keyOwners}, {"che cosa apre la chiave", p.keyScope}, {"cancello e operazioni", p.keyGate}, {"chiave tolta o scaduta", p.keyEnds},
		{"stato dei collegamenti", p.connectionStates}, {"avviso di chi ha smesso", p.stoppedNotices}, {"avviso della chiave", p.keyNotices},
	} {
		t.Run(s.name, func(t *testing.T) { p.e.retarget(t); s.run(t) })
	}
	p.hide(t)
	t.Run("applicazione riservata", func(t *testing.T) { p.e.retarget(t); p.connectionConfidential(t) })
}

// newKey crea una chiave per l'applicazione web, da chi ne risponde.
func (p *postureEnv) newKey(t *testing.T) (id, secret string) {
	t.Helper()
	k := p.e.a.outsider.do("POST", connectionsPath+"/"+p.webApp+"/keys", map[string]any{"days": 90}, http.StatusCreated)
	return k["id"].(string), k["secret"].(string)
}

func (p *postureEnv) pipeline(t *testing.T, secret string) *user {
	return &user{t: t, base: p.e.a.dso.base, c: &http.Client{Transport: bearerTransport(secret)}}
}

func deployBody(service, application string) map[string]any {
	svc := map[string]any{"name": service, "repository": "shop/" + service}
	if application != "" {
		svc["application"] = application
	}
	return map[string]any{"format": "regia.devsecops/v1", "service": svc, "version": "4.0.0", "environment": "prod", "status": "succeeded", "at": "2026-11-20T09:00:00Z", "external_ref": "k-" + service}
}

func (p *postureEnv) keyOwners(t *testing.T) {
	a, body := p.e.a, map[string]any{"days": 90}
	a.viewer.doRaw("POST", connectionsPath+"/"+p.webApp+"/keys", body).expect(t, http.StatusForbidden)
	a.outsider.doRaw("POST", connectionsPath+"/"+p.appID+"/keys", body).expect(t, http.StatusForbidden)
	a.outsider.doRaw("GET", connectionsPath+"/"+p.appID, nil).expect(t, http.StatusForbidden)
	p.e.b.dso.doRaw("POST", connectionsPath+"/"+p.webApp+"/keys", body).expect(t, http.StatusNotFound)
	a.outsider.doRaw("POST", connectionsPath+"/"+p.webApp+"/keys", map[string]any{"days": 9999}).expect(t, http.StatusUnprocessableEntity)
	taken := a.outsider.doRaw("POST", connectionsPath+"/"+p.webApp+"/keys", map[string]any{"days": 90, "service": "MAG-zeta-api"})
	taken.expect(t, http.StatusUnprocessableEntity)
	if !strings.Contains(taken.body, "key_service_taken") {
		t.Errorf("il nome di un servizio di altri si scopre subito: %s", taken.body)
	}
	a.outsider.do("POST", connectionsPath+"/"+p.webApp+"/keys", map[string]any{"days": 90, "service": p.webSvc}, http.StatusCreated)
	a.dso.do("POST", connectionsPath+"/"+p.webApp+"/keys", map[string]any{}, http.StatusCreated)
	for range 3 {
		p.newKey(t)
	}
	a.outsider.doRaw("POST", connectionsPath+"/"+p.webApp+"/keys", body).expect(t, http.StatusUnprocessableEntity)
	raw := a.outsider.doRaw("GET", connectionsPath+"/"+p.webApp, nil)
	raw.expect(t, http.StatusOK)
	if strings.Contains(raw.body, "secret") || strings.Contains(raw.body, "token_hash") {
		t.Errorf("il segreto si vede solo alla creazione: %s", raw.body)
	}
	if n := p.one("select count(*)::text from audit_log where tenant_id = $1 and action = 'devsecops.pipeline_key.create' and payload::text ~ 'myk_[A-Za-z0-9_-]{12}'"); n != "0" {
		t.Error("il segreto è finito nel registro")
	}
	p.exec(t, "delete from pipeline_keys where tenant_id = $1")
}

func (p *postureEnv) keyScope(t *testing.T) {
	_, secret := p.newKey(t)
	pipe := p.pipeline(t, secret)
	send := func(want int, body map[string]any) string {
		t.Helper()
		r := pipe.doRaw("POST", pushPath+"deployments", body)
		r.expect(t, want)
		return r.body
	}
	send(http.StatusAccepted, deployBody("web-nuovo", ""))
	if got := p.one("select application_element_id::text from services where tenant_id = $1 and name = 'web-nuovo'"); got != p.webApp {
		t.Errorf("un servizio nuovo è dell'applicazione della chiave: %s", got)
	}
	send(http.StatusAccepted, deployBody(p.webSvc, p.e.a.appCode))
	send(http.StatusUnprocessableEntity, deployBody("web-altro", "MAG"))
	send(http.StatusUnprocessableEntity, deployBody("web-altro", "non-esiste"))
	if body := send(http.StatusUnprocessableEntity, deployBody("mag-zeta-api", "")); !strings.Contains(body, "key_service_taken") {
		t.Errorf("il servizio di un'altra applicazione: %s", body)
	}
	p.exec(t, "insert into services (tenant_id, name) values ($1, 'senza-applicazione')")
	send(http.StatusUnprocessableEntity, deployBody("senza-applicazione", ""))
	if got := p.one("select count(*)::text from services where tenant_id = $1 and name = 'web-altro'"); got != "0" {
		t.Error("un invio rifiutato non lascia niente")
	}
	for _, c := range [][2]string{{"GET", "/api/v1/me"}, {"GET", connectionsPath}, {"GET", "/api/v1/devsecops/signals"}, {"GET", "/api/v1/elements/" + p.webApp},
		{"POST", "/api/v1/devsecops/services"}, {"POST", "/api/v1/devsecops/service-inventories"}, {"POST", connectionsPath + "/" + p.webApp + "/keys"}, {"POST", "/api/v1/me/tokens"}, {"POST", "/mcp"}} {
		if r := pipe.doRaw(c[0], c[1], map[string]any{}); r.status != http.StatusForbidden && r.status != http.StatusUnauthorized {
			t.Errorf("%s %s: %d, la chiave apre solo gli invii", c[0], c[1], r.status)
		}
	}
	// Chi l'ha creata se ne va: la pipeline continua.
	p.exec(t, "update members set status = 'suspended', suspended_source = 'admin' where tenant_id = $1 and id = '"+p.e.a.outsider.member+"'")
	again := deployBody("web-nuovo", "")
	again["external_ref"], again["version"] = "k-2", "4.0.1"
	send(http.StatusAccepted, again)
	p.exec(t, "update members set status = 'active', suspended_source = null where tenant_id = $1 and id = '"+p.e.a.outsider.member+"'")
}

func (p *postureEnv) keyGate(t *testing.T) {
	_, secret := p.newKey(t)
	pipe := p.pipeline(t, secret)
	ask := func(service, app string) rawResp {
		return pipe.doRaw("POST", pushPath+"gate", map[string]any{"format": "regia.devsecops/v1", "service": service, "application": app, "environment": "prod", "version": "4.0.0"})
	}
	// Aperto o chiuso, conta che risponda per l'applicazione della chiave.
	for _, r := range []rawResp{ask(p.webSvc, ""), ask("", "")} {
		if (r.status != http.StatusConflict && r.status != http.StatusOK) || !strings.Contains(r.body, p.webApp) {
			t.Errorf("il cancello della propria applicazione: %d %s", r.status, r.body)
		}
	}
	for _, r := range []rawResp{ask("", "MAG"), ask("mag-zeta-api", "")} {
		if r.status != http.StatusForbidden && r.status != http.StatusUnprocessableEntity {
			t.Errorf("il cancello di un'altra applicazione: %d %s", r.status, r.body)
		}
	}
	p.exec(t, `insert into ops_requests (tenant_id, number, kind, service_id, application_element_id, params_key, status, created_at, updated_at)
		select $1, 900 + row_number() over (order by name), 'rescan', id, application_element_id, 'k', 'running', now(), now() from services where tenant_id = $1 and name in ('mag-zeta-api', '`+p.webSvc+`')`)
	pipe.doRaw("POST", pushPath+"ops/requests/OP-901/status", map[string]any{"status": "succeeded"}).expect(t, http.StatusNotFound)
	pipe.doRaw("POST", pushPath+"ops/requests/OP-902/status", map[string]any{"status": "succeeded"}).expect(t, http.StatusOK)
}

func (p *postureEnv) keyEnds(t *testing.T) {
	id, secret := p.newKey(t)
	pipe, body := p.pipeline(t, secret), deployBody(p.webSvc, "")
	p.e.a.viewer.doRaw("DELETE", keysPath+id, nil).expect(t, http.StatusForbidden)
	p.e.b.dso.doRaw("DELETE", keysPath+id, nil).expect(t, http.StatusNotFound)
	if r := pipe.doRaw("POST", pushPath+"deployments", body); r.status >= 300 {
		t.Fatalf("la chiave valida scrive: %d %s", r.status, r.body)
	}
	p.e.a.outsider.do("DELETE", keysPath+id, nil, http.StatusOK)
	pipe.doRaw("POST", pushPath+"deployments", body).expect(t, http.StatusUnauthorized)
	_, secret = p.newKey(t)
	p.exec(t, "update pipeline_keys set expires_at = now() - interval '1 minute' where tenant_id = $1 and revoked_at is null")
	p.pipeline(t, secret).doRaw("POST", pushPath+"deployments", body).expect(t, http.StatusUnauthorized)
	p.exec(t, "delete from pipeline_keys where tenant_id = $1")
}

func (p *postureEnv) connection(t *testing.T, u *user, app string) map[string]any {
	t.Helper()
	for _, x := range postureList(u.do("GET", connectionsPath, nil, http.StatusOK), "applications") {
		if x["id"] == app {
			return x
		}
	}
	return nil
}

func (p *postureEnv) connectionStates(t *testing.T) {
	a := p.e.a
	p.exec(t, "delete from services where tenant_id = $1 and name in ('web-nuovo', 'senza-applicazione')")
	is := func(when, want, why string) {
		t.Helper()
		x := p.connection(t, a.dso, p.webApp)
		got := ""
		for _, s := range x["services"].([]any) {
			for _, w := range s.(map[string]any)["why"].([]any) {
				got = w.(map[string]any)["code"].(string)
			}
		}
		if x["state"] != want || got != why {
			t.Errorf("%s: %v %q, atteso %s %q", when, x["state"], got, want, why)
		}
	}
	is("vulnerabilità e rilasci, senza sapere dove gira", "part", "where_unknown")
	p.exec(t, "with p as (insert into platforms (tenant_id, name, kind) values ($1, 'Server delle prove', 'vm') returning id) update installations set exposure = 'internal', platform_id = p.id from p where tenant_id = $1")
	is("vulnerabilità, rilasci e dove gira", "all", "")
	p.exec(t, "update vuln_reports set received_at = "+testNow+" - interval '200 days' where tenant_id = $1 and service_id = (select id from services where tenant_id = $1 and name = '"+p.webSvc+"')")
	is("scansioni ferme", "part", "scans_stopped")
	// Un rilascio al giorno per un mese, poi il silenzio.
	p.exec(t, `insert into deployments (tenant_id, id, service_id, application_element_id, environment_id, version, status, started_at, received_at, external_ref)
		select $1, gen_random_uuid(), s.id, s.application_element_id, (select id from environments where tenant_id = $1 and name = 'prod'), '5.0.' || g, 'succeeded', `+testNow+` - make_interval(days => 15 + g), `+testNow+` - make_interval(days => 15 + g), 'g' || g
		from services s, generate_series(1, 30) g where s.tenant_id = $1 and s.name = '`+p.webSvc+`'`)
	p.exec(t, "delete from deployments where tenant_id = $1 and service_id = (select id from services where tenant_id = $1 and name = '"+p.webSvc+"') and received_at > "+testNow+" - interval '10 days'")
	p.exec(t, "update services set last_seen_at = "+testNow+" - interval '16 days' where tenant_id = $1 and name = '"+p.webSvc+"'")
	is("sedici giorni di silenzio per chi rilascia ogni giorno", "stopped", "stopped")
	if n := a.dso.do("GET", posturePath, nil, http.StatusOK)["stopped"]; n != 1.0 {
		t.Errorf("la sintesi non dice che una applicazione si è fermata: %v", n)
	}
	mine := p.connection(t, a.outsider, p.webApp)
	if mine["mine"] != true || mine["can_connect"] != true || p.connection(t, a.outsider, p.appID)["can_connect"] != false {
		t.Errorf("chi risponde di un'applicazione collega solo la sua: %v", mine)
	}
}

func (p *postureEnv) nightly(t *testing.T) func(event string) string {
	t.Helper()
	svc := devsecops.Register(engine.New(), nil)
	svc.Now = func() time.Time { return time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC) }
	if _, err := svc.CheckVulnerabilities(t.Context(), p.e.d); err != nil {
		t.Fatal(err)
	}
	return func(event string) string {
		return p.one("select count(*) || ' ' || coalesce(string_agg(distinct member_id::text, ','), '') from notifications where tenant_id = $1 and payload ->> 'event' = '" + event + "'")
	}
}

func (p *postureEnv) stoppedNotices(t *testing.T) {
	p.nightly(t)
	got := p.nightly(t)
	if n := got("connection_stopped"); n != "1 "+p.e.a.outsider.member {
		t.Errorf("un solo avviso, a chi ne risponde: %s", n)
	}
	if n := got("connections_stopped"); strings.HasPrefix(n, "0") {
		t.Error("la sicurezza non lo sa")
	}
	// Un silenzio vecchio non diventa un avviso, ma si legge nella pagina.
	p.exec(t, "delete from notifications where tenant_id = $1")
	p.exec(t, "update services set silence_told = null, last_seen_at = "+testNow+" - interval '60 days' where tenant_id = $1 and name = '"+p.webSvc+"'")
	p.exec(t, "update deployments set received_at = received_at - interval '45 days' where tenant_id = $1 and external_ref like 'g%'")
	if n := p.nightly(t)("connection_stopped"); !strings.HasPrefix(n, "0") {
		t.Errorf("silenzio vecchio: %s avvisi", n)
	}
}

func (p *postureEnv) keyNotices(t *testing.T) {
	p.exec(t, "delete from pipeline_keys where tenant_id = $1")
	p.newKey(t)
	if n := p.nightly(t)("pipeline_key_soon"); !strings.HasPrefix(n, "0") {
		t.Errorf("una chiave nuova non si segnala: %s", n)
	}
	p.exec(t, "update pipeline_keys set expires_at = now() + interval '20 days' where tenant_id = $1")
	p.nightly(t)
	if n := p.nightly(t)("pipeline_key_soon"); n != "1 "+p.e.a.outsider.member {
		t.Errorf("chiave in scadenza: %s", n)
	}
	p.newKey(t) // sostituita: la vecchia può scadere in silenzio
	p.exec(t, "update pipeline_keys set expires_at = now() - interval '1 day' where tenant_id = $1 and expiry_notice = 'soon'")
	if n := p.nightly(t)("pipeline_key_ended"); !strings.HasPrefix(n, "0") {
		t.Errorf("chiave già sostituita: %s", n)
	}
}

func (p *postureEnv) connectionConfidential(t *testing.T) {
	dso := p.e.a.dso
	if p.connection(t, dso, p.appID) != nil {
		t.Error("l'elenco mostra un'applicazione riservata")
	}
	dso.doRaw("GET", connectionsPath+"/"+p.appID, nil).expect(t, http.StatusNotFound)
	dso.doRaw("POST", connectionsPath+"/"+p.appID+"/keys", map[string]any{"days": 90}).expect(t, http.StatusNotFound)
}
