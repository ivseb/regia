//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

const posturePath = "/api/v1/devsecops/posture"

// postureEnv è l'organizzazione di confVulns con un gate attivo in produzione e il team di un'applicazione guidato da
// chi non legge le vulnerabilità di tutti.
type postureEnv struct {
	*confVulns
	webApp string
}

func newPostureEnv(t *testing.T) *postureEnv {
	t.Helper()
	e := dsoReleaseRegressionNew(t)
	p := &postureEnv{confVulns: confVulnsSeed(t, e)}
	a := e.a
	p.webApp = p.one("select element_id::text from ext_application where tenant_id = $1 and code = '" + a.appCode + "'")
	p.exec(t, "update findings set kev = true where tenant_id = $1 and cve = '"+p.sharedCVE+"'")
	p.exec(t, "update ext_application set criticality = 'critical', lifecycle = 'run' where tenant_id = $1")
	p.exec(t, "insert into org_units (tenant_id, name, kind, manager_id) values ($1, 'Squadra zeta', 'team', '"+a.outsider.member+"')")
	p.exec(t, "update ext_application set owner_team_id = (select id from org_units where tenant_id = $1 and name = 'Squadra zeta') where tenant_id = $1 and element_id = '"+p.webApp+"'")
	a.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": false, "override_hours": 24,
		"rules": []any{map[string]any{"kind": "vulnerabilities", "enabled": true, "level": "block", "params": map[string]any{"severity": "critical", "max": 0}}}}, http.StatusOK)
	// Le regole valgono da un'ora: gli orari delle installazioni arrivano senza i decimi di secondo.
	p.exec(t, "update gate_policies set created_at = now() - interval '1 hour' where tenant_id = $1")
	return p
}

func (p *postureEnv) exec(t *testing.T, q string) {
	t.Helper()
	if _, err := p.e.d.Owner.Exec(context.Background(), q, p.e.a.tenantID); err != nil {
		t.Fatal(q, err)
	}
}

// install registra in produzione una versione del servizio web uscita adesso.
func (p *postureEnv) install(t *testing.T, version string) {
	t.Helper()
	p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/deployments", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": p.webSvc, "repository": "shop/web-zeta-api", "application": p.e.a.appCode},
		"version": version, "environment": "prod", "status": "succeeded", "at": time.Now().UTC().Format(time.RFC3339), "external_ref": "z" + version}).expect(t, http.StatusAccepted)
}

func postureList(m map[string]any, key string) []map[string]any {
	out := []map[string]any{}
	for _, it := range m[key].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

func postureApp(m map[string]any) string { return m["application"].(map[string]any)["id"].(string) }

// TestSecurityPosture segue la sintesi della sicurezza dalle domande di chi decide alle risposte di chi risponde
// delle applicazioni.
func TestSecurityPosture(t *testing.T) {
	p := newPostureEnv(t)
	t.Run("problemi già usati in attacchi", func(t *testing.T) { p.e.retarget(t); p.exploited(t) })
	t.Run("versioni senza il via libera", func(t *testing.T) { p.e.retarget(t); p.unapproved(t) })
	t.Run("risposta a una deroga", func(t *testing.T) { p.e.retarget(t); p.waiver(t) })
	t.Run("chi risponde dell'applicazione", func(t *testing.T) { p.e.retarget(t); p.owner(t) })
	t.Run("dove si usa una libreria", func(t *testing.T) { p.e.retarget(t); p.library(t) })
	t.Run("report del mese", func(t *testing.T) { p.e.retarget(t); p.monthly(t) })
	t.Run("altra organizzazione", func(t *testing.T) { p.e.retarget(t); p.isolated(t) })
	t.Run("deroga chiusa in anticipo", func(t *testing.T) { p.e.retarget(t); p.closedEarly(t) })
	p.hide(t)
	t.Run("applicazione riservata", func(t *testing.T) { p.e.retarget(t); p.confidential(t) })
}

func (p *postureEnv) exploited(t *testing.T) {
	r := p.e.a.dso.do("GET", posturePath, nil, http.StatusOK)
	list := postureList(r, "exploited")
	if len(list) != 2 {
		t.Fatalf("attese le due applicazioni con la CVE sfruttata: %v", list)
	}
	for _, x := range list {
		if postureApp(x) == p.appID && x["problems"].([]any)[0].(map[string]any)["waiver"] != p.excID {
			t.Errorf("la deroga in attesa non si vede sul problema: %v", x)
		}
	}
	// Un falso positivo non è più un problema.
	p.exec(t, "update findings set stage = 'false_positive', closed_at = now() where tenant_id = $1 and id = '"+p.webFindID+"'")
	if n := len(postureList(p.e.a.dso.do("GET", posturePath, nil, http.StatusOK), "exploited")); n != 1 {
		t.Errorf("un falso positivo conta ancora: %d", n)
	}
	p.exec(t, "update findings set stage = 'open', closed_at = null where tenant_id = $1 and id = '"+p.webFindID+"'")
	// «Solo importanti» lascia fuori un'applicazione di criticità bassa, «tutte» la riprende.
	p.exec(t, "update ext_application set criticality = 'low', supports_critical_function = false where tenant_id = $1 and element_id = '"+p.webApp+"'")
	if n := len(postureList(p.e.a.dso.do("GET", posturePath, nil, http.StatusOK), "exploited")); n != 1 {
		t.Errorf("solo importanti: %d applicazioni, attesa 1", n)
	}
	if n := len(postureList(p.e.a.dso.do("GET", posturePath+"?scope=all", nil, http.StatusOK), "exploited")); n != 2 {
		t.Errorf("tutte: %d applicazioni, attese 2", n)
	}
	p.exec(t, "update ext_application set criticality = 'critical' where tenant_id = $1 and element_id = '"+p.webApp+"'")
}

func (p *postureEnv) unapproved(t *testing.T) {
	dso := p.e.a.dso
	p.install(t, "2.0.0")
	p.exec(t, "insert into gate_decisions (tenant_id, application_element_id, environment, version, outcome, raw_outcome, mode, digest, created_at) values ($1, '"+p.webApp+"', 'prod', '2.1.0', 'fail', 'fail', 'block', 'x', now() - interval '1 minute')")
	p.install(t, "2.1.0")
	p.exec(t, "insert into gate_decisions (tenant_id, application_element_id, environment, version, outcome, raw_outcome, mode, digest, created_at) values ($1, '"+p.webApp+"', 'prod', '2.2.0', 'pass', 'pass', 'block', 'y', now() - interval '1 minute')")
	p.install(t, "2.2.0")
	list := postureList(dso.do("GET", posturePath, nil, http.StatusOK), "unapproved")
	asked := map[string]bool{}
	var id string
	for _, x := range list {
		asked[x["version"].(string)] = x["asked"].(bool)
		if x["version"] == "2.0.0" {
			id = x["id"].(string)
		}
	}
	if len(asked) != 2 || asked["2.0.0"] || !asked["2.1.0"] {
		t.Fatalf("attese 2.0.0 mai chiesta e 2.1.0 uscita col no, senza la 2.2.0 approvata né ciò che c'era prima delle regole: %v", list)
	}
	ask := map[string]any{"kind": "release", "target": id, "message": "Che cosa è successo?"}
	p.e.a.viewer.doRaw("POST", posturePath+"/asks", ask).expect(t, http.StatusForbidden)
	dso.do("POST", posturePath+"/asks", ask, http.StatusCreated)
	// La stessa domanda nello stesso giorno non si ripete.
	dso.doRaw("POST", posturePath+"/asks", ask).expect(t, http.StatusUnprocessableEntity)
	p.e.a.viewer.doRaw("POST", posturePath+"/installs/"+id+"/seen", map[string]any{}).expect(t, http.StatusForbidden)
	dso.do("POST", posturePath+"/installs/"+id+"/seen", map[string]any{"note": "Correzione urgente"}, http.StatusOK)
	for _, x := range postureList(dso.do("GET", posturePath, nil, http.StatusOK), "unapproved") {
		if x["id"] == id && x["seen"] != true {
			t.Errorf("la presa visione non resta: %v", x)
		}
	}
	// Una versione senza domanda si può chiudere lo stesso.
	other := p.one("select id::text from deployments where tenant_id = $1 and version = '2.1.0'")
	dso.do("POST", posturePath+"/installs/"+other+"/seen", map[string]any{}, http.StatusOK)
}

func (p *postureEnv) waiver(t *testing.T) {
	a := p.e.a
	path := "/api/v1/devsecops/vuln/exceptions/" + p.excID + "/decision"
	w := postureList(a.dso.do("GET", posturePath, nil, http.StatusOK), "waivers")
	if len(w) != 1 || w[0]["pending"] != true || w[0]["can_decide"] != false {
		t.Fatalf("chi ha chiesto la deroga non la decide: %v", w)
	}
	if other := postureList(a.admin.do("GET", posturePath, nil, http.StatusOK), "waivers"); w[0]["by_you"] != true || len(other) != 1 || other[0]["by_you"] != false {
		t.Errorf("la richiesta è di chi l'ha fatta, e di nessun altro: %v, %v", w, other)
	}
	// Con una seconda firma da raccogliere, chi risponde per primo sa che non basta.
	p.exec(t, "insert into approval_steps select (jsonb_populate_record(st, jsonb_build_object('id', gen_random_uuid(), 'ordinal', st.ordinal + 1))).* from approval_steps st join vuln_exceptions x on x.tenant_id = st.tenant_id and x.approval_request_id = st.request_id where x.tenant_id = $1 and x.id = '"+p.excID+"'")
	if w := postureList(a.dso.do("GET", posturePath, nil, http.StatusOK), "waivers"); len(w) != 1 || len(w[0]["then"].([]any)) != 1 {
		t.Errorf("la seconda firma non si vede: %v", w)
	}
	p.exec(t, "delete from approval_steps where tenant_id = $1 and ordinal > 1 and request_id = (select approval_request_id from vuln_exceptions where id = '"+p.excID+"')")
	a.dso.doRaw("POST", path, map[string]any{"accept": true}).expect(t, http.StatusForbidden)
	a.viewer.doRaw("POST", path, map[string]any{"accept": true}).expect(t, http.StatusForbidden)
	// Rifiutare senza dire perché, o allungare la scadenza chiesta, non si può.
	a.approver.doRaw("POST", path, map[string]any{"accept": false}).expect(t, http.StatusUnprocessableEntity)
	a.approver.doRaw("POST", path, map[string]any{"accept": true, "until": "2027-06-01"}).expect(t, http.StatusUnprocessableEntity)
	// Chi decide può chiedere un chiarimento, e chi ha chiesto la deroga risponde.
	a.approver.do("POST", posturePath+"/asks", map[string]any{"kind": "waiver", "target": p.excID, "message": "Quale protezione c'è?"}, http.StatusCreated)
	askID := p.one("select id::text from security_asks where tenant_id = $1 and kind = 'waiver'")
	a.viewer.doRaw("POST", posturePath+"/asks/"+askID+"/answer", map[string]any{"answer": "Non lo so"}).expect(t, http.StatusForbidden)
	a.dso.do("POST", posturePath+"/asks/"+askID+"/answer", map[string]any{"answer": "Il filtro applicativo"}, http.StatusOK)
	// Chi amministra decide al posto di altri solo dicendo perché: il motivo della decisione non basta.
	a.admin.doRaw("POST", path, map[string]any{"accept": false, "reason": "Non accettata"}).expect(t, http.StatusUnprocessableEntity)
	if got := p.one("select status from vuln_exceptions where tenant_id = $1 and id = '" + p.excID + "'"); got != "pending" {
		t.Fatalf("deroga decisa d'ufficio senza motivazione: %s", got)
	}
	// Il giorno simulato delle prove è il 1° dicembre 2026.
	early := "2026-12-11"
	r := a.approver.do("POST", path, map[string]any{"accept": true, "until": early, "reason": "Altre protezioni"}, http.StatusOK)
	if r["status"] != "approved" || r["until"] != early {
		t.Fatalf("la deroga non è accettata con la scadenza anticipata: %v", r)
	}
	if got := p.one("select until::text from vuln_exceptions where tenant_id = $1 and id = '" + p.excID + "'"); got != early {
		t.Errorf("scadenza nel database: %s", got)
	}
	a.approver.doRaw("POST", path, map[string]any{"accept": true}).expect(t, http.StatusUnprocessableEntity)
	// Accettata e in scadenza: resta fra ciò che va rivisto, e compare fra le decisioni prese.
	o := a.dso.do("GET", posturePath, nil, http.StatusOK)
	if w := postureList(o, "waivers"); len(w) != 1 || w[0]["pending"] != false || w[0]["can_renew"] != true {
		t.Errorf("la deroga in scadenza non si può rinnovare: %v", w)
	}
	if d := postureList(o, "decided"); len(d) != 1 || d[0]["accepted"] != true || d[0]["by"] == "" {
		t.Errorf("la decisione non compare fra quelle prese: %v", d)
	}
}

// closedEarly: chi l'aveva chiesta e chi risponde dell'applicazione sanno che il problema torna da correggere. Un team
// senza referente avvisa i componenti di oggi, non chi ne è uscito.
func (p *postureEnv) closedEarly(t *testing.T) {
	a := p.e.a
	const exceptions = "/api/v1/devsecops/vuln/exceptions"
	notices := func(member string) string {
		return p.one("select count(*)::text from notifications where tenant_id = $1 and payload->>'event' = 'vuln_exception_revoked' and member_id = '" + member + "'")
	}
	check := func(want map[string]string) {
		t.Helper()
		for member, n := range want {
			if got := notices(member); got != n {
				t.Errorf("avvisi a %s: %s, attesi %s", p.one("select display_name from members where tenant_id = $1 and id = '"+member+"'"), got, n)
			}
		}
	}
	const squad = "(select id from org_units where tenant_id = $1 and name = 'Squadra zeta')"
	p.exec(t, "update ext_application set owner_team_id = "+squad+" where tenant_id = $1 and element_id = '"+p.appID+"'")
	p.exec(t, "insert into unit_members (tenant_id, unit_id, member_id) values ($1, "+squad+", '"+a.ed.member+"')")
	p.exec(t, "insert into unit_members (tenant_id, unit_id, member_id, valid_to) values ($1, "+squad+", '"+a.viewer.member+"', current_date - 1)")
	a.admin.do("POST", exceptions+"/"+p.excID+"/revoke", map[string]any{"comment": "La correzione è pronta"}, http.StatusOK)
	check(map[string]string{a.dso.member: "1", a.outsider.member: "1", a.ed.member: "0"})

	p.exec(t, "update org_units set manager_id = null where tenant_id = $1 and name = 'Squadra zeta'")
	again := a.dso.do("POST", exceptions, map[string]any{"ids": []string{p.findID}, "reason": "Di nuovo in attesa della patch", "until": "2027-02-01"}, http.StatusCreated)
	id := again["items"].([]any)[0].(map[string]any)["id"].(string)
	a.approver.do("POST", exceptions+"/"+id+"/decision", map[string]any{"accept": true, "reason": "Altre protezioni"}, http.StatusOK)
	a.admin.do("POST", exceptions+"/"+id+"/revoke", map[string]any{"comment": "La correzione è pronta"}, http.StatusOK)
	check(map[string]string{a.dso.member: "2", a.outsider.member: "1", a.ed.member: "1", a.viewer.member: "0"})
}

func (p *postureEnv) owner(t *testing.T) {
	a := p.e.a
	p.e.a.dso.do("POST", posturePath+"/asks", map[string]any{"kind": "control", "target": p.webApp, "message": "Manca la scansione del codice"}, http.StatusCreated)
	id := p.one("select id::text from security_asks where tenant_id = $1 and kind = 'control'")
	// Senza la lettura delle vulnerabilità la sintesi intera è negata, la propria no.
	p.exec(t, "update members set member_type = 'standard' where tenant_id = $1 and id = '"+a.outsider.member+"'")
	p.exec(t, "with r as (insert into roles (tenant_id, key, name, permissions) values ($1, 'squad_reader', 'Legge gli elementi', '{element.read}') returning id) insert into role_assignments (tenant_id, role_id, member_id) select $1, r.id, '"+a.outsider.member+"' from r")
	a.outsider.doRaw("GET", posturePath, nil).expect(t, http.StatusForbidden)
	a.ed.doRaw("GET", posturePath, nil).expect(t, http.StatusOK)
	p.exec(t, "update findings set due_at = now() - interval '40 days' where tenant_id = $1 and id = '"+p.webFindID+"'")
	mine := a.outsider.do("GET", posturePath+"?mine=1&scope=all", nil, http.StatusOK)
	if apps := postureList(mine, "mine"); len(apps) != 1 || apps[0]["id"] != p.webApp {
		t.Fatalf("chi guida il team deve vedere solo la sua applicazione: %v", apps)
	}
	if d := postureList(mine, "deadlines"); len(d) != 1 || d[0]["late"] != 1.0 {
		t.Errorf("la scadenza passata non si vede: %v", d)
	}
	a.viewer.doRaw("POST", posturePath+"/asks/"+id+"/answer", map[string]any{"answer": "Fatto"}).expect(t, http.StatusForbidden)
	a.outsider.doRaw("POST", posturePath+"/asks/"+id+"/answer", map[string]any{"answer": " "}).expect(t, http.StatusUnprocessableEntity)
	a.outsider.do("POST", posturePath+"/asks/"+id+"/answer", map[string]any{"answer": "La colleghiamo entro venerdì"}, http.StatusOK)
	a.outsider.doRaw("POST", posturePath+"/asks/"+id+"/answer", map[string]any{"answer": "Di nuovo"}).expect(t, http.StatusUnprocessableEntity)
	for _, c := range postureList(a.dso.do("GET", posturePath, nil, http.StatusOK), "coverage") {
		if postureApp(c) == p.webApp && c["ask"].(map[string]any)["answer"] != "La colleghiamo entro venerdì" {
			t.Errorf("la risposta non torna a chi l'ha chiesta: %v", c)
		}
	}
	// Chi amministra risponde al posto di altri solo spiegando perché.
	p.exec(t, "delete from security_asks where tenant_id = $1 and kind = 'control'")
	a.dso.do("POST", posturePath+"/asks", map[string]any{"kind": "control", "target": p.webApp}, http.StatusCreated)
	id = p.one("select id::text from security_asks where tenant_id = $1 and kind = 'control'")
	a.admin.doRaw("POST", posturePath+"/asks/"+id+"/answer", map[string]any{"answer": "Rispondo io"}).expect(t, http.StatusUnprocessableEntity)
}

func (p *postureEnv) library(t *testing.T) {
	a := p.e.a
	a.dso.doRaw("GET", posturePath+"/library?q=z", nil).expect(t, http.StatusUnprocessableEntity)
	push := func(service, path string, body map[string]any) {
		body["service"] = map[string]any{"name": service, "repository": "shop/" + service, "application": a.appCode}
		a.writeCli.doRaw("POST", "/api/v1/devsecops/"+path, body).expect(t, http.StatusAccepted)
	}
	push(p.webSvc, "sboms", map[string]any{"format": "regia.devsecops/v1", "version": "2.2.0", "document": map[string]any{"bomFormat": "CycloneDX", "specVersion": "1.5",
		"components": []any{map[string]any{"type": "library", "name": "zetalib", "version": "3.1.0", "purl": "pkg:npm/zetalib@3.1.0"}}}})
	unlisted := func() (services string) {
		r := a.dso.do("GET", posturePath+"/library?q=zetalib", nil, http.StatusOK)
		if uses := postureList(r, "uses"); len(uses) != 1 || uses[0]["service"] != p.webSvc || uses[0]["version"] != "3.1.0" {
			t.Fatalf("la libreria non si trova: %v", r)
		}
		for _, u := range postureList(r, "unknown") {
			if postureApp(u) == p.webApp {
				services += jsonString(u["services"])
			}
		}
		return services
	}
	if s := unlisted(); s != "" {
		t.Errorf("di questa applicazione si conosce tutto: %s", s)
	}
	// Un componente senza elenco basta per non poter escludere la libreria dall'applicazione.
	push("web-zeta-jobs", "deployments", map[string]any{"format": "regia.devsecops/v1", "version": "1.0.0", "environment": "prod", "status": "succeeded",
		"at": time.Now().UTC().Format(time.RFC3339), "external_ref": "zjobs"})
	if s := unlisted(); s != `["web-zeta-jobs"]` {
		t.Errorf("non dice quale componente resta fuori: %q", s)
	}
}

// monthly: chi lo chiede riceve un avviso solo al cambio di mese, una volta, con i suoi filtri.
func (p *postureEnv) monthly(t *testing.T) {
	a, ctx := p.e.a, context.Background()
	a.outsider.doRaw("PUT", posturePath+"/monthly", map[string]any{"on": true}).expect(t, http.StatusForbidden)
	a.dso.do("PUT", posturePath+"/monthly", map[string]any{"on": true, "query": "days=90&all=1"}, http.StatusOK)
	if r := a.dso.do("GET", posturePath+"/monthly", nil, http.StatusOK); r["on"] != true {
		t.Fatalf("l'avviso non risulta acceso: %v", r)
	}
	dso := devsecops.Register(engine.New(), nil)
	count := func() string {
		return p.one("select count(*)::text from notifications where tenant_id = $1 and payload->>'event' = 'security_report' and payload->>'query' = 'all=1&days=90'")
	}
	for _, step := range []struct {
		at   time.Time
		want string
	}{{time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC), "0"}, {time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC), "1"}, {time.Date(2027, 1, 20, 9, 0, 0, 0, time.UTC), "1"}} {
		dso.Now = func() time.Time { return step.at }
		if _, err := dso.SendMonthlyReports(ctx, p.e.d); err != nil {
			t.Fatal(err)
		}
		if n := count(); n != step.want {
			t.Errorf("%s: %s avvisi, attesi %s", step.at.Format(time.DateOnly), n, step.want)
		}
	}
	a.dso.do("PUT", posturePath+"/monthly", map[string]any{"on": false}, http.StatusOK)
	if r := a.dso.do("GET", posturePath+"/monthly", nil, http.StatusOK); r["on"] != false {
		t.Errorf("l'avviso resta acceso: %v", r)
	}
}

func (p *postureEnv) isolated(t *testing.T) {
	b := p.e.b
	b.dso.doRaw("POST", "/api/v1/devsecops/vuln/exceptions/"+p.excID+"/decision", map[string]any{"accept": true}).expect(t, http.StatusNotFound)
	b.dso.doRaw("POST", posturePath+"/asks", map[string]any{"kind": "exploited", "target": p.webApp}).expect(t, http.StatusUnprocessableEntity)
	dep := p.one("select id::text from deployments where tenant_id = $1 and version = '2.0.0'")
	b.dso.doRaw("POST", posturePath+"/installs/"+dep+"/seen", map[string]any{}).expect(t, http.StatusNotFound)
	if r := b.dso.do("GET", posturePath+"?scope=all", nil, http.StatusOK); len(postureList(r, "exploited")) != 0 {
		t.Errorf("un'organizzazione legge i dati di un'altra: %v", r)
	}
}

func (p *postureEnv) confidential(t *testing.T) {
	dso := p.e.a.dso
	for _, path := range []string{posturePath + "?scope=all&days=366", posturePath + "?application=" + p.appID, posturePath + "/library?q=zeta"} {
		body := dso.doRaw("GET", path, nil).body
		for _, m := range append([]string{p.appID, p.svcID, p.excID}, confVulnsMarkers...) {
			if strings.Contains(body, m) {
				t.Errorf("%s mostra «%s» di un'applicazione riservata", path, m)
			}
		}
	}
	dep := p.one("select id::text from deployments where tenant_id = $1 and version = '9.41.7'")
	dso.doRaw("POST", posturePath+"/asks", map[string]any{"kind": "exploited", "target": p.appID}).expect(t, http.StatusNotFound)
	dso.doRaw("POST", posturePath+"/asks", map[string]any{"kind": "waiver", "target": p.excID}).expect(t, http.StatusNotFound)
	dso.doRaw("POST", posturePath+"/installs/"+dep+"/seen", map[string]any{}).expect(t, http.StatusNotFound)
}
