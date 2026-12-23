//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

const fleetPath = "/api/v1/devsecops/fleet"

// TestFleet segue un'applicazione da quando manda solo controlli a quando gira in due ambienti con versioni diverse.
func TestFleet(t *testing.T) {
	p := newPostureEnv(t)
	p.exec(t, "update findings set kev = false, severity = 'critical' where tenant_id = $1 and cve = '"+p.sharedCVE+"'")
	for _, s := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"non ancora pubblicata", p.fleetDevelopment}, {"stessa versione ovunque", p.fleetEverywhere}, {"corretta solo in produzione", p.fleetBehind},
		{"fuori dal controllo delle versioni", p.fleetLoose}, {"asset logici", p.fleetAssets}, {"moduli separati", p.fleetModules}, {"chi può", p.fleetPermissions},
	} {
		t.Run(s.name, func(t *testing.T) { p.e.retarget(t); s.run(t) })
	}
	p.hide(t)
	t.Run("applicazione riservata", func(t *testing.T) {
		p.e.retarget(t)
		for _, q := range []string{"", "?application=" + p.appID} {
			body := p.e.a.dso.doRaw("GET", fleetPath+q, nil).body
			if strings.Contains(body, p.appID) || strings.Contains(body, p.onlyCVE) {
				t.Errorf("%s mostra un'applicazione riservata", q)
			}
		}
	})
}

func (p *postureEnv) fleetApp(t *testing.T, app string) map[string]any {
	t.Helper()
	x := find(postureList(p.e.a.dso.do("GET", fleetPath, nil, http.StatusOK), "items"), app)
	if x == nil {
		t.Fatalf("l'applicazione %s non è nell'elenco", app)
	}
	return x
}

// places: come sta l'applicazione in ogni ambiente.
func places(x map[string]any) map[string]string {
	out := map[string]string{}
	for _, p := range postureList(x, "places") {
		out[p["name"].(string)] = p["state"].(string)
	}
	return out
}

func (p *postureEnv) webRuns(t *testing.T, env, version string, minute int) {
	t.Helper()
	p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/deployments", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": p.webSvc, "repository": "shop/web-zeta-api", "application": p.e.a.appCode},
		"version": version, "environment": env, "status": "succeeded", "at": time.Date(2026, 11, 30, 8, minute, 0, 0, time.UTC).Format(time.RFC3339), "external_ref": env + version}).expect(t, http.StatusAccepted)
}

func (p *postureEnv) fleetDevelopment(t *testing.T) {
	p.exec(t, "update ext_application set lifecycle = null where tenant_id = $1 and element_id = '"+p.webApp+"'")
	x := p.fleetApp(t, p.webApp)
	if x["zone"] != "development" || x["when"] != "before" || x["priority"] != "planned" || !slices.Contains(reachWhy(x), "unreleased") {
		t.Errorf("mai installata, con un problema nei controlli: va corretta prima di uscire: %v", x)
	}
	if len(places(x)) != 0 || x["checked_at"] == nil {
		t.Errorf("non gira da nessuna parte ma è stata controllata: %v", x)
	}
	// Se chi la segue dice che è in uso, non la si presenta come «non ancora pubblicata».
	p.exec(t, "update ext_application set lifecycle = 'run' where tenant_id = $1 and element_id = '"+p.webApp+"'")
	if x = p.fleetApp(t, p.webApp); x["development"] != false || x["zone"] == "development" {
		t.Errorf("in uso secondo il catalogo: %v", x)
	}
	p.exec(t, "update ext_application set lifecycle = null where tenant_id = $1 and element_id = '"+p.webApp+"'")
}

func (p *postureEnv) fleetEverywhere(t *testing.T) {
	p.webRuns(t, "collaudo", "1.0.0", 20)
	p.webRuns(t, "prod", "1.0.0", 21)
	x := p.fleetApp(t, p.webApp)
	if at := places(x); at["prod"] != "grave" || at["collaudo"] != "grave" {
		t.Errorf("il problema gira in tutti e due gli ambienti: %v", at)
	}
	if x["development"] != false || x["zone"] == "development" {
		t.Errorf("ora gira in produzione: %v", x)
	}
	f := postureList(x, "fixes")
	if len(f) != 1 || f[0]["package"] != "zetalib" || f[0]["loose"] != false || len(f[0]["where"].([]any)) != 2 {
		t.Errorf("una correzione, in due ambienti: %v", f)
	}
}

func (p *postureEnv) fleetBehind(t *testing.T) {
	p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/vuln-reports", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": p.webSvc, "repository": "shop/web-zeta-api", "application": p.e.a.appCode},
		"version": "1.1.0", "scanner": "grype", "scanned_at": "2026-11-30T08:30:00Z", "vulnerabilities": []any{}}).expect(t, http.StatusAccepted)
	p.webRuns(t, "prod", "1.1.0", 31)
	p.exec(t, "update findings set stage = 'closed', closed_reason = 'auto', closed_at = now() where tenant_id = $1 and id = '"+p.webFindID+"'")
	x := p.fleetApp(t, p.webApp)
	if at := places(x); at["prod"] != "fine" || at["collaudo"] != "grave" {
		t.Errorf("produzione a posto, collaudo no: %v", at)
	}
	if x["grave"] != 1.0 || x["due_at"] != nil || x["when"] != "later" {
		t.Errorf("il problema rimasto in collaudo conta, senza la scadenza della produzione: %v", x)
	}
	// Una versione mai controllata non è una versione a posto.
	p.webRuns(t, "prova", "9.9.9", 32)
	if at := places(p.fleetApp(t, p.webApp)); at["prova"] != "unchecked" {
		t.Errorf("versione mai controllata: %v", at)
	}
}

func (p *postureEnv) fleetLoose(t *testing.T) {
	id := p.e.a.admin.do("POST", "/api/v1/devsecops/vuln/manual", map[string]any{"application": p.webApp, "kind": "pentest", "title": "Accesso senza password", "severity": "critical"}, http.StatusCreated)["id"].(string)
	p.exec(t, "update findings set service_id = (select id from services where tenant_id = $1 and name = '"+p.webSvc+"') where tenant_id = $1 and id = '"+id+"'")
	x := p.fleetApp(t, p.webApp)
	for _, f := range postureList(x, "fixes") {
		if f["package"] == "" && (f["loose"] != true || !slices.Contains(f["where"].([]any), any("prod"))) {
			t.Errorf("trovato da una prova: sta in produzione e non nel controllo della versione: %v", f)
		}
	}
	if places(x)["prod"] != "grave" {
		t.Errorf("la produzione ha un problema trovato da una prova: %v", places(x))
	}
	p.exec(t, "delete from findings where tenant_id = $1 and id = '"+id+"'")
}

func (p *postureEnv) fleetAssets(t *testing.T) {
	p.exec(t, "delete from relations where tenant_id = $1 and target_id = '"+p.webApp+"' and source_id in (select element_id from ext_logical_asset where tenant_id = $1)")
	if got := postureList(p.fleetApp(t, p.webApp), "assets"); len(got) != 0 {
		t.Fatalf("senza legami non ha asset: %v", got)
	}
	p.exec(t, "insert into relations (tenant_id, type_id, source_id, target_id) select $1, rt.id, x.element_id, '"+p.webApp+"' from relation_types rt, ext_logical_asset x where rt.tenant_id = $1 and rt.key = 'composed_of' and x.tenant_id = $1 order by x.element_id limit 1")
	if got := postureList(p.fleetApp(t, p.webApp), "assets"); len(got) != 1 || got[0]["title"] == "" {
		t.Errorf("l'asset logico non si vede: %v", got)
	}
}

func (p *postureEnv) fleetPermissions(t *testing.T) {
	a := p.e.a
	p.exec(t, "update members set member_type = 'standard' where tenant_id = $1 and id = '"+a.outsider.member+"'")
	p.exec(t, "with r as (insert into roles (tenant_id, key, name, permissions) values ($1, 'squad_reader', 'Legge gli elementi', '{element.read}') returning id) insert into role_assignments (tenant_id, role_id, member_id) select $1, r.id, '"+a.outsider.member+"' from r")
	a.outsider.doRaw("GET", fleetPath, nil).expect(t, http.StatusForbidden)
	mine := postureList(a.outsider.do("GET", fleetPath+"?mine=1", nil, http.StatusOK), "items")
	if len(mine) != 1 || postureApp(mine[0]) != p.webApp {
		t.Errorf("chi guida il team vede solo la sua: %v", mine)
	}
	if one := postureList(a.dso.do("GET", fleetPath+"?application="+p.webApp, nil, http.StatusOK), "items"); len(one) != 1 || postureApp(one[0]) != p.webApp {
		t.Errorf("una sola applicazione: %v", one)
	}
	if other := p.e.b.dso.doRaw("GET", fleetPath, nil).body; strings.Contains(other, p.webApp) {
		t.Error("un'altra organizzazione vede l'applicazione")
	}
}

// fleetModules: Architettura e DevSecOps si accendono da soli. Senza la prima l'elenco e i dati dell'applicazione restano;
// senza la seconda l'elenco non c'è.
func (p *postureEnv) fleetModules(t *testing.T) {
	admin := p.e.a.admin
	modules := func(architecture, devsecops bool) {
		admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": architecture, "devsecops": devsecops}}, http.StatusOK)
	}
	modules(false, true)
	if x := p.fleetApp(t, p.webApp); len(postureList(x, "assets")) != 1 {
		t.Errorf("con Architettura spenta l'elenco perde gli asset: %v", x)
	}
	admin.do("GET", "/api/v1/elements/"+p.webApp, nil, http.StatusOK)
	modules(true, false)
	p.e.a.dso.doRaw("GET", fleetPath, nil).expect(t, http.StatusNotFound)
	modules(true, true)
}
