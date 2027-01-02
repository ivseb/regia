//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

const closuresPath = "/api/v1/devsecops/vuln/closures/"

// TestSecondPersonOnClosures segue la conferma di una seconda persona: finché manca, un problema dichiarato «non ci
// riguarda» o «falso positivo» resta aperto e ferma il rilascio come prima.
func TestSecondPersonOnClosures(t *testing.T) {
	p := newPostureEnv(t)
	t.Run("spenta, basta una persona", func(t *testing.T) { p.e.retarget(t); p.oneIsEnough(t) })
	p.policy(t, map[string]any{"second_person": "critical"})
	t.Run("falso positivo", func(t *testing.T) { p.e.retarget(t); p.falsePositive(t) })
	t.Run("non ci riguarda", func(t *testing.T) { p.e.retarget(t); p.notAffected(t) })
	t.Run("d'ufficio", func(t *testing.T) { p.e.retarget(t); p.byAdmin(t) })
}

// policy cambia le regole delle vulnerabilità lasciando il resto com'è.
func (p *postureEnv) policy(t *testing.T, change map[string]any) {
	t.Helper()
	a := p.e.a
	pol := a.admin.do("GET", "/api/v1/devsecops/vuln/config", nil, http.StatusOK)["policy"].(map[string]any)
	delete(pol, "default")
	delete(pol, "updated_at")
	for k, v := range change {
		pol[k] = v
	}
	a.admin.do("PUT", "/api/v1/devsecops/vuln/config/policy", pol, http.StatusOK)
}

func (p *postureEnv) stage(id string) string {
	return p.one("select stage from findings where tenant_id = $1 and id = '" + id + "'")
}

func (p *postureEnv) reopen(t *testing.T) {
	t.Helper()
	p.exec(t, "update findings set stage = 'open', status = 'open', closed_at = null where tenant_id = $1 and id = '"+p.webFindID+"'")
}

// blocked dice se il rilascio in produzione del servizio web è fermo per le vulnerabilità.
func (p *postureEnv) blocked(t *testing.T) bool {
	t.Helper()
	o := p.e.a.admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": p.e.a.appCode, "environment": "prod", "version": "1.0.0", "service": p.webSvc}, http.StatusOK)
	return o["result"] == "fail"
}

func (p *postureEnv) sayFalse(t *testing.T, u *user) map[string]any {
	t.Helper()
	return u.do("POST", "/api/v1/devsecops/vuln/bulk", map[string]any{"ids": []string{p.webFindID}, "action": "false_positive", "note": "La funzione colpita non è compilata"}, http.StatusOK)
}

func (p *postureEnv) closure(t *testing.T, u *user) map[string]any {
	t.Helper()
	l := postureList(u.do("GET", posturePath, nil, http.StatusOK), "closures")
	if len(l) != 1 {
		t.Fatalf("attesa una conferma da dare: %v", l)
	}
	return l[0]
}

func (p *postureEnv) oneIsEnough(t *testing.T) {
	if r := p.sayFalse(t, p.e.a.dso); r["waiting"].(float64) != 0 || p.stage(p.webFindID) != "false_positive" {
		t.Fatalf("a regola spenta basta una persona: %v, %s", r, p.stage(p.webFindID))
	}
	p.reopen(t)
}

func (p *postureEnv) falsePositive(t *testing.T) {
	a := p.e.a
	if !p.blocked(t) {
		t.Fatal("il rilascio con una CVE critica doveva essere fermo")
	}
	r := p.sayFalse(t, a.dso)
	if r["waiting"].(float64) != 1 || r["changed"].(float64) != 0 || p.stage(p.webFindID) != "open" {
		t.Fatalf("il problema critico doveva restare aperto in attesa: %v, %s", r, p.stage(p.webFindID))
	}
	if !p.blocked(t) {
		t.Fatal("il rilascio passa prima della conferma")
	}
	c := p.closure(t, a.dso)
	if c["can_decide"] == true {
		t.Error("chi ha dichiarato non è la seconda persona")
	}
	if c["by_you"] != true || p.closure(t, a.admin)["by_you"] != false {
		t.Error("la dichiarazione è di chi l'ha fatta, e di nessun altro")
	}
	path := closuresPath + "false_positive/" + c["id"].(string) + "/decision"
	a.dso.doRaw("POST", path, map[string]any{"accept": true}).expect(t, http.StatusForbidden)
	a.viewer.doRaw("POST", path, map[string]any{"accept": true}).expect(t, http.StatusForbidden)
	a.admin.doRaw("POST", path, map[string]any{"accept": false}).expect(t, http.StatusUnprocessableEntity)
	a.admin.do("POST", path, map[string]any{"accept": false, "note": "La funzione c'è"}, http.StatusOK)
	if p.stage(p.webFindID) != "open" {
		t.Error("senza la conferma il problema resta da correggere")
	}
	p.sayFalse(t, a.dso)
	c = p.closure(t, a.admin)
	path = closuresPath + "false_positive/" + c["id"].(string) + "/decision"
	a.admin.do("POST", path, map[string]any{"accept": true}, http.StatusOK)
	if p.stage(p.webFindID) != "false_positive" || p.blocked(t) {
		t.Errorf("con la conferma il problema non conta più: %s", p.stage(p.webFindID))
	}
	a.admin.doRaw("POST", path, map[string]any{"accept": true}).expect(t, http.StatusUnprocessableEntity)
	p.reopen(t)
}

func (p *postureEnv) notAffected(t *testing.T) {
	a := p.e.a
	r := a.dso.do("POST", "/api/v1/devsecops/vuln/statements", map[string]any{"cve": p.sharedCVE, "application": p.webApp, "status": "not_affected",
		"justification": "vulnerable_code_not_in_execute_path", "note": "Non si usa quella parte", "until": time.Now().AddDate(0, 3, 0).Format("2006-01-02")}, http.StatusCreated)
	if r["applied"].(float64) != 0 || r["waiting"].(float64) != 1 || p.stage(p.webFindID) != "open" || !p.blocked(t) {
		t.Fatalf("la dichiarazione doveva aspettare la seconda persona: %v, %s", r, p.stage(p.webFindID))
	}
	c := p.closure(t, a.admin)
	if c["by_you"] != false || p.closure(t, a.dso)["by_you"] != true {
		t.Error("il «non ci riguarda» è di chi l'ha scritto, e di nessun altro")
	}
	path := closuresPath + "statement/" + c["id"].(string) + "/decision"
	a.dso.doRaw("POST", path, map[string]any{"accept": true}).expect(t, http.StatusForbidden)
	a.admin.do("POST", path, map[string]any{"accept": true}, http.StatusOK)
	if p.stage(p.webFindID) != "not_affected" || p.blocked(t) {
		t.Errorf("con la conferma il problema non ci riguarda: %s", p.stage(p.webFindID))
	}
	p.exec(t, "update vuln_statements set revoked_at = now() where tenant_id = $1 and id = '"+c["id"].(string)+"'")
	p.reopen(t)
}

func (p *postureEnv) byAdmin(t *testing.T) {
	a := p.e.a
	p.sayFalse(t, a.admin)
	c := p.closure(t, a.admin)
	if c["by_admin"] != true {
		t.Fatalf("su una dichiarazione propria chi amministra decide d'ufficio: %v", c)
	}
	path := closuresPath + "false_positive/" + c["id"].(string) + "/decision"
	if r := a.admin.doRaw("POST", path, map[string]any{"accept": true}); r.status < 400 {
		t.Fatalf("d'ufficio senza motivo: %d", r.status)
	}
	a.admin.withReason("POST", path, map[string]any{"accept": true}, "Sono l'unica persona in turno", http.StatusOK)
	if p.stage(p.webFindID) != "false_positive" {
		t.Error("la decisione d'ufficio non ha avuto effetto")
	}
	p.reopen(t)
}

// TestExploitedDeadline: un problema già usato in attacchi scade secondo la sua regola, contata da quando si sa.
func TestExploitedDeadline(t *testing.T) {
	p := newPostureEnv(t)
	p.exec(t, "update findings set first_seen = now() - interval '40 days', kev_since = now() - interval '1 day' where tenant_id = $1 and id = '"+p.webFindID+"'")
	days := func(id string) string {
		return p.one("select coalesce(round(extract(epoch from due_at - now()) / 86400)::text, '-') from findings where tenant_id = $1 and id = '" + id + "'")
	}
	p.policy(t, map[string]any{})
	before := days(p.webFindID)
	p.policy(t, map[string]any{"exploited_days": 3})
	if got := days(p.onlyFindID); got == "2" {
		t.Errorf("la regola non vale per un problema mai usato in attacchi: %s", got)
	}
	// La tabella può già dare una data più vicina: vale la prima delle due.
	p.exec(t, "update findings set first_seen = now() where tenant_id = $1 and id = '"+p.webFindID+"'")
	p.policy(t, map[string]any{"exploited_days": 3})
	if got := days(p.webFindID); got != "2" {
		t.Errorf("scadenza a %s giorni, attesi 2 (prima della regola %s)", got, before)
	}
	pol := p.e.a.admin.do("GET", "/api/v1/devsecops/vuln/config", nil, http.StatusOK)["policy"].(map[string]any)
	delete(pol, "default")
	delete(pol, "updated_at")
	pol["exploited_days"] = 120
	p.e.a.admin.doRaw("PUT", "/api/v1/devsecops/vuln/config/policy", pol).expect(t, http.StatusUnprocessableEntity)
}

// TestGateCodeFindings: segreti e difetti del codice fermano il rilascio della versione in cui sono stati trovati.
func TestGateCodeFindings(t *testing.T) {
	p := newPostureEnv(t)
	a := p.e.a
	rule := func(params map[string]any) {
		a.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": false, "override_hours": 24,
			"rules": []any{map[string]any{"kind": "code_findings", "enabled": true, "level": "block", "params": params}}}, http.StatusOK)
	}
	check := func(version, commit string) (string, string) {
		body := map[string]any{"application": a.appCode, "environment": "prod", "version": version, "service": p.webSvc}
		if commit != "" {
			body["commit"] = commit
		}
		o := a.admin.do("POST", "/api/v1/devsecops/gate/preview", body, http.StatusOK)
		var said []string
		for _, r := range postureList(o, "reasons") {
			said = append(said, r["message"].(string))
		}
		return o["result"].(string), strings.Join(said, " ")
	}
	scan := func(version, commit string, findings ...any) {
		a.writeCli.doRaw("POST", "/api/v1/devsecops/findings", map[string]any{"format": "regia.devsecops/v1",
			"service":  map[string]any{"name": p.webSvc, "repository": "shop/web-zeta-api", "application": a.appCode},
			"category": "secret", "version": version, "commit": commit, "scanned_at": time.Now().UTC().Format(time.RFC3339), "findings": append([]any{}, findings...)}).expect(t, http.StatusAccepted)
	}
	secret := map[string]any{"rule": "aws-key", "severity": "high", "file": "conf/app.yml", "line": 3}
	rule(map[string]any{"categories": []string{"secret"}, "severity": "high", "max": 0, "require_scan": true})
	if res, said := check("3.0.0", ""); res != "fail" || !strings.Contains(said, "non è stata fatta la ricerca di segreti") {
		t.Fatalf("senza analisi obbligatoria: %s %s", res, said)
	}
	scan("3.0.0", "aaa1111", secret)
	scan("3.1.0", "bbb2222")
	if res, said := check("3.0.0", ""); res != "fail" || !strings.Contains(said, "1 segreto nel codice") {
		t.Errorf("il segreto non ferma la sua versione: %s %s", res, said)
	}
	if res, said := check("3.1.0", ""); res != "pass" {
		t.Errorf("la versione pulita è ferma per il segreto di un'altra: %s %s", res, said)
	}
	// Lo stesso commit con un altro nome di versione usa la sua analisi, un commit diverso no.
	if res, _ := check("3.0.0-rc1", "aaa1111"); res != "fail" {
		t.Error("lo stesso commit doveva portare lo stesso esito")
	}
	if res, said := check("3.2.0", "ccc3333"); res != "fail" || !strings.Contains(said, "non è stata fatta") {
		t.Errorf("un commit mai analizzato passa: %s %s", res, said)
	}
	// A richiesta contano solo i segreti che funzionano ancora, a qualunque gravità.
	rule(map[string]any{"categories": []string{"secret"}, "severity": "critical", "max": 0, "require_scan": true, "valid_only": true})
	if res, said := check("3.0.0", ""); res != "pass" {
		t.Errorf("un segreto di cui non si sa se funziona ferma il rilascio: %s %s", res, said)
	}
	p.exec(t, "update findings set validity = 'valid' where tenant_id = $1 and category = 'secret'")
	if res, said := check("3.0.0", ""); res != "fail" {
		t.Errorf("un segreto che funziona ancora doveva fermare il rilascio: %s %s", res, said)
	}
	// Ciò che una persona ha escluso non conta più.
	p.exec(t, "update findings set stage = 'false_positive', closed_at = now() where tenant_id = $1 and category = 'secret'")
	if res, said := check("3.0.0", ""); res != "pass" {
		t.Errorf("un falso positivo ferma ancora il rilascio: %s %s", res, said)
	}
	a.admin.doRaw("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "override_enabled": false, "override_hours": 24,
		"rules": []any{map[string]any{"kind": "code_findings", "enabled": true, "level": "block", "params": map[string]any{"categories": []string{}, "severity": "high"}}}}).expect(t, http.StatusUnprocessableEntity)
}
