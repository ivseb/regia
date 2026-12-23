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

const actionsPath = "/api/v1/devsecops/actions"

// TestActions segue una richiesta della sicurezza dalla domanda alla conferma: chi la fa vede sempre a chi tocca, e che sia
// corretta lo dice un controllo.
func TestActions(t *testing.T) {
	p := newPostureEnv(t)
	p.exec(t, "delete from vuln_exceptions where tenant_id = $1 and application_id = '"+p.webApp+"'")
	p.exec(t, "update findings set severity = 'critical' where tenant_id = $1 and id = '"+p.webFindID+"'")
	// Chi risponde legge l'applicazione, ma non le vulnerabilità di tutti: altrimenti non riceverebbe gli avvisi.
	p.exec(t, "update members set member_type = 'standard' where tenant_id = $1 and id = '"+p.e.a.outsider.member+"'")
	p.exec(t, "with r as (insert into roles (tenant_id, key, name, permissions) values ($1, 'squad_reader', 'Legge gli elementi', '{element.read}') returning id) insert into role_assignments (tenant_id, role_id, member_id) select $1, r.id, '"+p.e.a.outsider.member+"' from r")
	p.webRuns(t, "collaudo", "1.0.0", 20)
	p.webRuns(t, "prod", "1.0.0", 21)
	for _, s := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"chiesta e presa in carico", p.actionTaken}, {"più tempo", p.actionTime}, {"fatta ma c'è ancora", p.actionBack},
		{"confermata da un controllo", p.actionChecked}, {"domande", p.actionQuestions}, {"chi può", p.actionPermissions}, {"rischio accettato o fuori questione", p.actionSetAside},
	} {
		if !t.Run(s.name, func(t *testing.T) { p.e.retarget(t); s.run(t) }) {
			return
		}
	}
	p.hide(t)
	t.Run("applicazione riservata", func(t *testing.T) {
		p.e.retarget(t)
		p.exec(t, "insert into security_asks (tenant_id, id, kind, application_id, message, asked_at) values ($1, gen_random_uuid(), 'reach', '"+p.appID+"', 'segreto-zeta', now())")
		if body := p.e.a.dso.doRaw("GET", actionsPath, nil).body; strings.Contains(body, p.appID) || strings.Contains(body, "segreto-zeta") {
			t.Error("le azioni mostrano un'applicazione riservata")
		}
	})
}

func (p *postureEnv) askFix(t *testing.T) string {
	t.Helper()
	p.e.a.dso.do("POST", posturePath+"/asks", map[string]any{"kind": "reach", "target": p.webApp, "message": "Aggiornate zetalib"}, http.StatusCreated)
	return p.one("select id::text from security_asks where tenant_id = $1 and kind = 'reach' and closed_at is null")
}

// action è la richiesta come la vede chi fa sicurezza.
func (p *postureEnv) action(t *testing.T, id string) map[string]any {
	t.Helper()
	for _, a := range postureList(p.e.a.dso.do("GET", actionsPath, nil, http.StatusOK), "asks") {
		if a["id"] == id {
			return a
		}
	}
	t.Fatalf("la richiesta %s non è nell'elenco", id)
	return nil
}

func stepBody(step, note, until string) map[string]any {
	return map[string]any{"step": step, "note": note, "until": until}
}

func (p *postureEnv) wantState(t *testing.T, id, state, waits string) map[string]any {
	t.Helper()
	a := p.action(t, id)
	if a["state"] != state || a["waits"] != waits {
		t.Fatalf("è %v e tocca a %v; attesi %s e %s: %v", a["state"], a["waits"], state, waits, a)
	}
	return a
}

func (p *postureEnv) actionTaken(t *testing.T) {
	id := p.askFix(t)
	a := p.wantState(t, id, "sent", "owner")
	if a["left"] != 1.0 || a["total"] != 1.0 || len(a["where"].([]any)) != 2 || a["by_you"] != true || a["yours"] != false {
		t.Errorf("un problema chiesto, in due ambienti, da chi guarda: %v", a)
	}
	if f := postureList(a, "fixes"); len(f) != 1 || f[0]["package"] != "zetalib" {
		t.Errorf("non dice che cosa correggere: %v", f)
	}
	p.e.a.outsider.do("POST", actionsPath+"/"+id+"/steps", stepBody("take", "", ""), http.StatusOK)
	if a = p.wantState(t, id, "taken", "owner"); a["taken_by"] == "" {
		t.Errorf("non dice chi l'ha presa: %v", a)
	}
	// Chi risponde vede la stessa richiesta, e tocca a lui.
	mine := postureList(p.e.a.outsider.do("GET", actionsPath+"?mine=1", nil, http.StatusOK), "asks")
	if len(mine) != 1 || mine[0]["yours"] != true || mine[0]["owns"] != true {
		t.Errorf("chi risponde non trova la richiesta fra le sue: %v", mine)
	}
}

func (p *postureEnv) actionTime(t *testing.T) {
	a := p.e.a
	id := p.one("select id::text from security_asks where tenant_id = $1 and kind = 'reach' and closed_at is null")
	p.exec(t, "update security_asks set due_on = current_date + 3 where tenant_id = $1 and id = '"+id+"'")
	path := actionsPath + "/" + id + "/steps"
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }
	a.outsider.doRaw("POST", path, stepBody("time", "", day(20))).expect(t, http.StatusUnprocessableEntity)
	a.outsider.doRaw("POST", path, stepBody("time", "Serve una finestra", day(1))).expect(t, http.StatusUnprocessableEntity)
	a.dso.doRaw("POST", path, stepBody("grant", "", "")).expect(t, http.StatusUnprocessableEntity)
	a.outsider.do("POST", path, stepBody("time", "Serve una finestra", day(20)), http.StatusOK)
	p.wantState(t, id, "time", "security")
	a.dso.doRaw("POST", path, stepBody("refuse", "", "")).expect(t, http.StatusUnprocessableEntity)
	a.dso.do("POST", path, stepBody("refuse", "È già usato in attacchi", ""), http.StatusOK)
	if x := p.wantState(t, id, "taken", "owner"); x["due"] == day(20) || x["reply"] != "È già usato in attacchi" {
		t.Errorf("la data non doveva cambiare: %v", x)
	}
	a.outsider.do("POST", path, stepBody("time", "Solo due settimane", day(14)), http.StatusOK)
	a.dso.do("POST", path, stepBody("grant", "", ""), http.StatusOK)
	if x := p.wantState(t, id, "taken", "owner"); x["due"] != day(14) || x["wanted"] != "" {
		t.Errorf("la data nuova non vale: %v", x)
	}
}

func (p *postureEnv) scan(t *testing.T, version, at string, vulns []any) {
	t.Helper()
	p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/vuln-reports", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": p.webSvc, "repository": "shop/web-zeta-api", "application": p.e.a.appCode},
		"version": version, "scanner": "grype", "scanned_at": at, "vulnerabilities": vulns}).expect(t, http.StatusAccepted)
}

func (p *postureEnv) confirmAll(t *testing.T) {
	t.Helper()
	dso := devsecops.Register(engine.New(), nil)
	if _, err := dso.CheckVulnerabilities(context.Background(), p.e.d); err != nil {
		t.Fatal(err)
	}
}

func (p *postureEnv) notices(event string) string {
	return p.one("select count(*)::text from notifications where tenant_id = $1 and payload->>'event' = '" + event + "'")
}

func (p *postureEnv) actionBack(t *testing.T) {
	id := p.one("select id::text from security_asks where tenant_id = $1 and kind = 'reach' and closed_at is null")
	p.e.a.outsider.do("POST", actionsPath+"/"+id+"/steps", stepBody("done", "Uscita con la 1.0.1", ""), http.StatusOK)
	p.wantState(t, id, "done", "check")
	// Lo stesso controllo di prima non smentisce nessuno: serve uno nuovo.
	p.confirmAll(t)
	p.wantState(t, id, "done", "check")
	p.exec(t, "update security_asks set done_at = now() - interval '2 hours', taken_at = now() - interval '3 hours' where tenant_id = $1 and id = '"+id+"'")
	p.exec(t, "update vuln_reports set scanned_at = now() - interval '1 hour' where tenant_id = $1")
	p.confirmAll(t)
	if a := p.wantState(t, id, "back", "owner"); len(a["found_where"].([]any)) == 0 || a["found_at"] == nil {
		t.Errorf("non dice dove c'è ancora: %v", a)
	}
	if p.notices("action_back") != "2" {
		t.Errorf("avvisi: %s, attesi uno a chi risponde e uno a chi ha chiesto", p.notices("action_back"))
	}
	p.confirmAll(t)
	if p.notices("action_back") != "2" {
		t.Error("lo stesso controllo ha avvisato due volte")
	}
}

func (p *postureEnv) actionChecked(t *testing.T) {
	id := p.one("select id::text from security_asks where tenant_id = $1 and kind = 'reach' and closed_at is null")
	p.scan(t, "1.1.0", time.Now().UTC().Format(time.RFC3339), []any{})
	p.exec(t, "update findings set stage = 'closed', closed_reason = 'auto', closed_at = now() where tenant_id = $1 and application_element_id = '"+p.webApp+"'")
	p.webRuns(t, "prod", "1.1.0", 40)
	p.confirmAll(t)
	// In collaudo gira ancora la versione vecchia: non è finita.
	if a := p.action(t, id); a["state"] == "closed" || len(a["where"].([]any)) != 1 {
		t.Fatalf("corretta solo in produzione: %v", a)
	}
	p.webRuns(t, "collaudo", "1.1.0", 41)
	p.confirmAll(t)
	if a := p.wantState(t, id, "closed", ""); a["outcome"] != "checked" {
		t.Errorf("la chiude il controllo: %v", a)
	}
	p.e.a.outsider.doRaw("POST", actionsPath+"/"+id+"/steps", stepBody("done", "", "")).expect(t, http.StatusUnprocessableEntity)
}

func (p *postureEnv) actionQuestions(t *testing.T) {
	a := p.e.a
	p.exec(t, "delete from security_asks where tenant_id = $1")
	p.install(t, "3.0.0")
	dep := p.one("select id::text from deployments where tenant_id = $1 and version = '3.0.0' limit 1")
	a.dso.do("POST", posturePath+"/asks", map[string]any{"kind": "release", "target": dep}, http.StatusCreated)
	id := p.one("select id::text from security_asks where tenant_id = $1 and kind = 'release'")
	if x := p.wantState(t, id, "sent", "owner"); x["about"] != "3.0.0" {
		t.Errorf("non dice di quale versione parla: %v", x)
	}
	a.outsider.doRaw("POST", actionsPath+"/"+id+"/steps", stepBody("done", "", "")).expect(t, http.StatusUnprocessableEntity)
	a.dso.doRaw("POST", actionsPath+"/"+id+"/steps", stepBody("seen", "", "")).expect(t, http.StatusUnprocessableEntity)
	a.outsider.do("POST", posturePath+"/asks/"+id+"/answer", map[string]any{"answer": "Correzione urgente"}, http.StatusOK)
	p.wantState(t, id, "answered", "security")
	a.dso.do("POST", actionsPath+"/"+id+"/steps", stepBody("seen", "", ""), http.StatusOK)
	if x := p.wantState(t, id, "closed", ""); x["outcome"] != "seen" {
		t.Errorf("la risposta è stata letta: %v", x)
	}
}

func (p *postureEnv) actionPermissions(t *testing.T) {
	a := p.e.a
	a.dso.do("POST", posturePath+"/asks", map[string]any{"kind": "control", "target": p.webApp}, http.StatusCreated)
	id := p.one("select id::text from security_asks where tenant_id = $1 and kind = 'control' and closed_at is null")
	path := actionsPath + "/" + id + "/steps"
	a.viewer.doRaw("POST", path, stepBody("take", "", "")).expect(t, http.StatusForbidden)
	a.outsider.doRaw("POST", path, stepBody("withdraw", "", "")).expect(t, http.StatusForbidden)
	a.dso.doRaw("POST", path, stepBody("boh", "", "")).expect(t, http.StatusUnprocessableEntity)
	// Chi amministra lo fa al posto di altri solo spiegando perché.
	a.admin.doRaw("POST", path, stepBody("take", "", "")).expect(t, http.StatusUnprocessableEntity)
	if other := p.e.b.dso.doRaw("GET", actionsPath, nil).body; strings.Contains(other, id) {
		t.Error("un'altra organizzazione vede la richiesta")
	}
	p.e.b.dso.doRaw("POST", path, stepBody("withdraw", "", "")).expect(t, http.StatusNotFound)
	a.dso.do("POST", path, stepBody("withdraw", "Non serve più", ""), http.StatusOK)
	p.wantState(t, id, "closed", "")
}

// actionSetAside: si decide su una libreria, non su ogni codice; la decisione si ritrova fra le azioni.
func (p *postureEnv) actionSetAside(t *testing.T) {
	a := p.e.a
	p.exec(t, "delete from security_asks where tenant_id = $1")
	p.exec(t, "update findings set stage = 'open', closed_at = null, closed_reason = null where tenant_id = $1 and id = '"+p.webFindID+"'")
	path := actionsPath + "/decisions"
	in := func(choice, pkg, reason string) map[string]any {
		return map[string]any{"application": p.webApp, "package": pkg, "choice": choice, "reason": reason, "justification": "vulnerable_code_not_in_execute_path",
			"until": time.Now().UTC().AddDate(0, 0, 20).Format(time.DateOnly)}
	}
	a.dso.doRaw("POST", path, in("accept", "mai-vista", "x")).expect(t, http.StatusUnprocessableEntity)
	a.dso.doRaw("POST", path, in("accept", "zetalib", "")).expect(t, http.StatusUnprocessableEntity)
	a.outsider.doRaw("POST", path, in("accept", "zetalib", "Non adesso")).expect(t, http.StatusForbidden)
	// Per un'altra organizzazione è come un'applicazione senza problemi: non si capisce se esiste.
	p.e.b.dso.doRaw("POST", path, in("accept", "zetalib", "Non adesso")).expect(t, http.StatusUnprocessableEntity)
	r := a.dso.do("POST", path, in("accept", "zetalib", "Si aggiorna con la prossima versione"), http.StatusCreated)
	if r["problems"] != 1.0 {
		t.Errorf("riguarda un problema: %v", r)
	}
	all := a.dso.do("GET", actionsPath, nil, http.StatusOK)
	found := 0
	for _, w := range postureList(all, "waivers") {
		if postureApp(w) == p.webApp {
			found++
		}
	}
	for _, w := range postureList(all, "decided") {
		if postureApp(w) == p.webApp {
			found++
		}
	}
	if found != 1 {
		t.Errorf("la richiesta di accettare il rischio non si ritrova: %v", all)
	}
	p.exec(t, "update findings set exception_id = null, stage = 'open' where tenant_id = $1 and id = '"+p.webFindID+"'")
	p.exec(t, "delete from vuln_exceptions where tenant_id = $1 and application_id = '"+p.webApp+"'")
	if r = a.dso.do("POST", path, in("not_ours", "zetalib", "Quella funzione non si chiama"), http.StatusCreated); r["problems"] != 1.0 {
		t.Errorf("riguarda un problema: %v", r)
	}
}
