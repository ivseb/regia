//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

// TestReleaseNotices: gli avvisi su ciò che un rilascio ha appena cambiato, cioè un'applicazione aperta a Internet e una
// versione in uso senza il via libera. Ognuno parte una volta, a chi risponde dell'applicazione e a chi fa sicurezza.
func TestReleaseNotices(t *testing.T) {
	p := newPostureEnv(t)
	p.squadLead(t)
	for _, s := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"aperta a Internet", p.noticeOpened}, {"da confermare", p.noticeOpensWaiting}, {"senza via libera", p.noticeUnapproved}, {"tante insieme", p.noticeDigest},
	} {
		t.Run(s.name, func(t *testing.T) { p.e.retarget(t); s.run(t) })
	}
	p.hide(t)
	t.Run("applicazione riservata", func(t *testing.T) { p.e.retarget(t); p.noticeConfidential(t) })
}

// squadLead fa di chi guida la squadra dell'applicazione web una persona che può leggerla: senza, gli avvisi non gli arrivano.
func (p *postureEnv) squadLead(t *testing.T) string {
	t.Helper()
	lead := p.e.a.outsider.member
	p.exec(t, "update members set member_type = 'standard' where tenant_id = $1 and id = '"+lead+"'")
	p.exec(t, "with r as (insert into roles (tenant_id, key, name, permissions) values ($1, 'squad_reader', 'Legge gli elementi', '{element.read}') returning id) insert into role_assignments (tenant_id, role_id, member_id) select $1, r.id, '"+lead+"' from r")
	return lead
}

// tell fa un giro del lavoro periodico, due volte: la seconda non deve aggiungere niente.
func (p *postureEnv) tell(t *testing.T) {
	t.Helper()
	svc := devsecops.Register(engine.New(), nil)
	count := func() string { return p.one("select count(*)::text from notifications where tenant_id = $1") }
	var after string
	for i := range 2 {
		if _, err := svc.CheckVulnerabilities(t.Context(), p.e.d); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			after = count()
		}
	}
	if again := count(); again != after {
		t.Errorf("il secondo giro ripete gli avvisi: %s, poi %s", after, again)
	}
}

// told conta gli avvisi di una persona e svuota la sua casella, così ogni passo riparte da zero.
func (p *postureEnv) told(event, member, where string) string {
	return p.one("select count(*)::text from notifications where tenant_id = $1 and member_id = '" + member + "' and payload ->> 'event' = '" + event + "'" + where)
}

func (p *postureEnv) forget(t *testing.T) {
	t.Helper()
	p.exec(t, "delete from notifications where tenant_id = $1")
}

func (p *postureEnv) deployTo(t *testing.T, env, exposure string, at time.Time) {
	t.Helper()
	body := map[string]any{"format": "regia.devsecops/v1", "service": map[string]any{"name": p.webSvc, "repository": "shop/web-zeta-api", "application": p.e.a.appCode},
		"version": "4.0.0", "environment": env, "status": "succeeded", "at": at.Format(time.RFC3339), "external_ref": env + at.Format(time.RFC3339)}
	if exposure != "" {
		body["exposure"] = exposure
	}
	p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/deployments", body).expect(t, http.StatusAccepted)
}

// serverNow: l'orologio del server di prova è fermo.
func (p *postureEnv) serverNow() time.Time { return time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC) }

func (p *postureEnv) noticeOpened(t *testing.T) {
	lead, security, at := p.e.a.outsider.member, p.e.a.dso.member, p.serverNow()
	p.deployTo(t, "collaudo-n", "internal", at)
	p.tell(t)
	if got := p.told("app_opened", security, ""); got != "0" {
		t.Fatalf("un'installazione interna non si segnala: %s", got)
	}
	p.deployTo(t, "collaudo-n", "internet", at.Add(time.Minute))
	p.tell(t)
	where := " and payload ->> 'environment' = 'collaudo-n' and payload ->> 'waiting' is null and element_id = '" + p.webApp + "'"
	if got := p.told("app_opened", lead, where+" and payload ->> 'security' is null"); got != "1" {
		t.Errorf("chi risponde dell'applicazione: %s avvisi, atteso 1", got)
	}
	if got := p.told("app_opened", security, where+" and payload ->> 'security' = 'true'"); got != "1" {
		t.Errorf("la sicurezza: %s avvisi, atteso 1", got)
	}
	p.forget(t)
	// Un'applicazione che c'era già e di cui non si sapeva niente è scoperta, non aperta. Un rilascio di mesi fa nemmeno.
	p.deployTo(t, "collaudo-s", "", at)
	p.deployTo(t, "collaudo-s", "internet", at.Add(time.Minute))
	p.deployTo(t, "collaudo-v", "internet", at.AddDate(0, -3, 0))
	p.tell(t)
	if got := p.told("app_opened", security, ""); got != "0" {
		t.Errorf("scoperta o vecchia: %s avvisi, atteso nessuno", got)
	}
	p.deployTo(t, "collaudo-p", "internet", at)
	p.tell(t)
	if got := p.told("app_opened", security, ""); got != "1" {
		t.Errorf("nata aperta: %s avvisi, atteso 1", got)
	}
	p.forget(t)
}

func (p *postureEnv) noticeOpensWaiting(t *testing.T) {
	security, at := p.e.a.dso.member, p.serverNow()
	byHand := func(env string) {
		p.deployTo(t, env, "", at)
		p.exec(t, `update installations set exposure = 'internal', addresses = '[{"url":"","exposure":"internal","note":""}]' where tenant_id = $1
			and environment_id = (select id from environments where tenant_id = $1 and name = '`+env+`')`)
		p.deployTo(t, env, "internet", at.Add(time.Minute))
	}
	byHand("collaudo-m")
	p.tell(t)
	if got := p.told("app_opened", security, " and payload ->> 'waiting' = 'true' and payload ->> 'environment' = 'collaudo-m'"); got != "1" {
		t.Errorf("il rilascio contraddice una persona: %s avvisi, atteso 1", got)
	}
	// La pagina che l'avviso apre lo mostra anche se è un ambiente di prova, senza chiedere di vederli tutti.
	if d := postureList(p.e.a.dso.do("GET", reachPath+"/missing", nil, http.StatusOK), "differences"); len(d) != 1 || d[0]["opens"] != true {
		t.Errorf("«Da completare» non mostra il collaudo che si apre a Internet: %v", d)
	}
	p.forget(t)
	byHand("collaudo-k")
	p.exec(t, "update installations set declared_kept = true where tenant_id = $1 and opened_at is not null")
	p.tell(t)
	if got := p.told("app_opened", security, ""); got != "0" {
		t.Errorf("una persona ha già deciso: %s avvisi, atteso nessuno", got)
	}
	p.forget(t)
}

func (p *postureEnv) noticeUnapproved(t *testing.T) {
	lead, security := p.e.a.outsider.member, p.e.a.dso.member
	age := func(version string) {
		p.exec(t, "update deployments set started_at = started_at - interval '20 minutes' where tenant_id = $1 and version = '"+version+"'")
	}
	p.install(t, "5.0.0")
	p.tell(t)
	if got := p.told("release_unapproved", security, ""); got != "0" {
		t.Fatalf("la risposta può ancora arrivare: %s avvisi", got)
	}
	age("5.0.0")
	p.tell(t)
	for who, member := range map[string]string{"chi ne risponde": lead, "sicurezza": security} {
		if got := p.told("release_unapproved", member, " and payload ->> 'version' = '5.0.0' and payload ->> 'asked' is null and element_id = '"+p.webApp+"'"); got != "1" {
			t.Errorf("%s: %s avvisi, atteso 1", who, got)
		}
	}
	p.forget(t)
	// La stessa versione rimessa nello stesso posto non si ripete.
	p.exec(t, "update deployments set external_ref = 'prima' where tenant_id = $1 and version = '5.0.0'")
	p.install(t, "5.0.0")
	p.exec(t, "update deployments set started_at = started_at - interval '30 minutes' where tenant_id = $1 and version = '5.0.0' and approval_told_at is null")
	p.tell(t)
	if got := p.told("release_unapproved", security, ""); got != "0" {
		t.Errorf("la stessa versione si ripete: %s", got)
	}
	decide := func(version, outcome string) {
		p.exec(t, fmt.Sprintf("insert into gate_decisions (tenant_id, application_element_id, environment, version, outcome, raw_outcome, mode, digest, created_at) values ($1, '%s', 'prod', '%s', '%s', '%s', 'block', '%s', now() - interval '30 minutes')", p.webApp, version, outcome, outcome, version))
		p.install(t, version)
		age(version)
	}
	decide("5.1.0", "pass")
	p.tell(t)
	if got := p.told("release_unapproved", security, ""); got != "0" {
		t.Errorf("con il via libera non si avvisa: %s", got)
	}
	decide("5.2.0", "fail")
	p.tell(t)
	if got := p.told("release_unapproved", lead, " and payload ->> 'version' = '5.2.0' and payload ->> 'asked' = 'true'"); got != "1" {
		t.Errorf("via libera negato: %s avvisi, atteso 1", got)
	}
	p.forget(t)
}

// noticeDigest: oltre tre applicazioni la sicurezza riceve un solo riassunto, chi ne risponde sempre il suo avviso.
func (p *postureEnv) noticeDigest(t *testing.T) {
	security, at := p.e.a.dso.member, p.serverNow()
	for i := range 4 {
		code := fmt.Sprintf("NTC%d", i)
		p.e.a.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Avvisata " + code, "code": code}, http.StatusCreated)
		p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/deployments", map[string]any{"format": "regia.devsecops/v1",
			"service": map[string]any{"name": "ntc-" + code, "application": code}, "version": "1", "environment": "collaudo-n", "status": "succeeded",
			"at": at.Format(time.RFC3339), "external_ref": code, "exposure": "internet"}).expect(t, http.StatusAccepted)
	}
	p.tell(t)
	if one, all := p.told("app_opened", security, ""), p.told("apps_opened", security, " and payload ->> 'count' = '4'"); one != "0" || all != "1" {
		t.Errorf("quattro insieme: %s avvisi singoli e %s riassunti, attesi 0 e 1", one, all)
	}
	p.forget(t)
}

// noticeConfidential: chi fa sicurezza e non vede l'applicazione non ne riceve il nome; chi la vede sì.
func (p *postureEnv) noticeConfidential(t *testing.T) {
	p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/deployments", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "mag-zeta-api", "repository": "shop/mag-zeta-api", "application": "MAG"}, "version": "9.41.8", "environment": "collaudo-r",
		"status": "succeeded", "at": p.serverNow().Format(time.RFC3339), "external_ref": "riservata", "exposure": "internet"}).expect(t, http.StatusAccepted)
	p.tell(t)
	if got := p.told("app_opened", p.e.a.dso.member, ""); got != "0" {
		t.Errorf("chi non vede l'applicazione riservata ha ricevuto %s avvisi", got)
	}
	if got := p.told("app_opened", p.e.a.dso2.member, ""); got != "1" {
		t.Errorf("chi la vede: %s avvisi, atteso 1", got)
	}
}
