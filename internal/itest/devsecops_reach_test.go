//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"regia/internal/devtools/fakeai"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
)

const (
	reachPath       = "/api/v1/devsecops/reach"
	platformsPath   = "/api/v1/devsecops/platforms"
	protectionsPath = "/api/v1/devsecops/protections"
)

// TestReachFromInternet segue un problema grave da quando non si sa dove gira l'applicazione a quando una protezione lo
// ferma, e poi non lo ferma più.
func TestReachFromInternet(t *testing.T) {
	p := newPostureEnv(t)
	p.exec(t, "update findings set kev = false, severity = 'critical' where tenant_id = $1 and cve = '"+p.sharedCVE+"'")
	// La prima applicazione chiama la seconda, che tiene dati di persone.
	p.exec(t, "insert into relations (tenant_id, type_id, source_id, target_id) select $1, id, '"+p.webApp+"', '"+p.appID+"' from relation_types where tenant_id = $1 and ea_category = 'dependency' order by key limit 1")
	p.exec(t, "update ext_application set data_classification = 'personal' where tenant_id = $1 and element_id = '"+p.appID+"'")
	for _, s := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"finché non si sa", p.reachUnknown}, {"piattaforme", p.platforms}, {"proposte da confermare", p.describe}, {"foglio di calcolo", p.sheet}, {"percorso", p.path},
		{"protezione che ferma", p.shield}, {"prova che scade", p.retest}, {"una sola installazione", p.oneInstallation}, {"rischio accettato senza più protezione", p.lostShield}, {"chi può", p.reachPermissions},
		{"dichiarato dalla pipeline", p.declared}, {"consiglio dell'AI", p.advice},
	} {
		t.Run(s.name, func(t *testing.T) { p.e.retarget(t); s.run(t) })
	}
	p.hide(t)
	t.Run("applicazione riservata", func(t *testing.T) { p.e.retarget(t); p.reachConfidential(t) })
}

func (p *postureEnv) reach(t *testing.T) map[string]any {
	t.Helper()
	return p.e.a.dso.do("GET", reachPath+"?scope=all", nil, http.StatusOK)
}

func reachWhy(x map[string]any) []string {
	var out []string
	for _, w := range x["why"].([]any) {
		out = append(out, w.(string))
	}
	return out
}

func find(list []map[string]any, app string) map[string]any {
	for _, x := range list {
		if postureApp(x) == app {
			return x
		}
	}
	return nil
}

func (p *postureEnv) installation() string {
	return p.one("select i.id::text from installations i join services s on s.tenant_id = i.tenant_id and s.id = i.service_id join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id where i.tenant_id = $1 and s.name = '" + p.webSvc + "' and e.is_production")
}

func (p *postureEnv) reachUnknown(t *testing.T) {
	x := find(postureList(p.reach(t), "others"), p.webApp)
	if x == nil || x["priority"] != "soon" || !slices.Contains(reachWhy(x), "unknown") {
		t.Fatalf("senza sapere da dove si raggiunge è «presto», non «a posto»: %v", x)
	}
}

func (p *postureEnv) platforms(t *testing.T) {
	dso := p.e.a.dso
	p.install(t, "2.0.0")
	id := dso.do("POST", platformsPath, map[string]any{"name": "Siti pubblici", "kind": "cloud_service", "provider": "aws", "location": "Milano", "patched_by": "provider"}, http.StatusOK)["id"].(string)
	dso.doRaw("POST", platformsPath, map[string]any{"name": "siti pubblici"}).expect(t, http.StatusUnprocessableEntity)
	dso.doRaw("POST", platformsPath, map[string]any{"name": "Altra", "provider": "ibm"}).expect(t, http.StatusUnprocessableEntity)
	dso.doRaw("POST", platformsPath, map[string]any{"name": " "}).expect(t, http.StatusUnprocessableEntity)
	p.e.a.viewer.doRaw("POST", platformsPath, map[string]any{"name": "Mia"}).expect(t, http.StatusForbidden)
	p.e.b.dso.doRaw("PUT", platformsPath+"/"+id, map[string]any{"name": "Rubata"}).expect(t, http.StatusNotFound)
	inst := p.installation()
	p.e.a.admin.do("PATCH", "/api/v1/devsecops/installations/"+inst, map[string]any{"platform_id": id}, http.StatusOK)
	dso.doRaw("DELETE", platformsPath+"/"+id, nil).expect(t, http.StatusUnprocessableEntity)
	list := postureList(dso.do("GET", platformsPath, nil, http.StatusOK), "items")
	if len(list) != 1 || list[0]["applications"] != 1.0 || list[0]["location"] != "Milano" {
		t.Errorf("la piattaforma non conta ciò che ci gira: %v", list)
	}
	// Un servizio archiviato non si vede più: non conta e non impedisce di togliere la piattaforma.
	p.exec(t, "update services set archived_at = now() where tenant_id = $1 and id = (select service_id from installations where id = '"+inst+"')")
	if list = postureList(dso.do("GET", platformsPath, nil, http.StatusOK), "items"); list[0]["installations"] != 0.0 {
		t.Errorf("la piattaforma conta un servizio archiviato: %v", list)
	}
	dso.do("DELETE", platformsPath+"/"+id, nil, http.StatusOK)
	p.exec(t, "update services set archived_at = null where tenant_id = $1 and id = (select service_id from installations where id = '"+inst+"')")
	p.exec(t, "update platforms set archived_at = null where tenant_id = $1 and id = '"+id+"'")
}

func (p *postureEnv) describe(t *testing.T) {
	dso := p.e.a.dso
	p.exec(t, "update installations set url = 'https://web.reparto.internal', addresses = '[{\"url\":\"https://web.reparto.internal\",\"exposure\":\"\",\"note\":\"\"}]' where tenant_id = $1 and id = '"+p.installation()+"'")
	m := dso.do("GET", reachPath+"/missing", nil, http.StatusOK)
	var g map[string]any
	for _, x := range postureList(m, "groups") {
		if x["network"] == "reparto.internal" {
			g = x
		}
	}
	if g == nil || g["exposure"] != "internal" || g["exposure_from"] != "private" || g["sure"] != true {
		t.Fatalf("un nome che non si risolve da Internet si propone come interno: %v", m)
	}
	body := map[string]any{"installations": []string{p.installation()}, "exposure": "internal"}
	p.e.a.viewer.doRaw("POST", reachPath+"/missing", body).expect(t, http.StatusForbidden)
	p.e.b.dso.doRaw("POST", reachPath+"/missing", body).expect(t, http.StatusNotFound)
	dso.do("POST", reachPath+"/missing", body, http.StatusOK)
	x := find(postureList(p.reach(t), "others"), p.webApp)
	if x == nil || x["reach"] != "internal" || x["priority"] != "planned" {
		t.Errorf("un'applicazione interna che nessuno raggiunge si pianifica: %v", x)
	}
	// Confermare non riscrive ciò che qualcuno ha già detto.
	body["exposure"] = "internet"
	dso.do("POST", reachPath+"/missing", body, http.StatusOK)
	if got := p.one("select exposure from installations where tenant_id = $1 and id = '" + p.installation() + "'"); got != "internal" {
		t.Errorf("la conferma ha cambiato un'esposizione già scritta: %s", got)
	}
}

func (p *postureEnv) path(t *testing.T) {
	p.exec(t, "update members set member_type = 'standard' where tenant_id = $1 and id = '"+p.e.a.outsider.member+"'")
	p.exec(t, "with r as (insert into roles (tenant_id, key, name, permissions) values ($1, 'squad_reader', 'Legge gli elementi', '{element.read}') returning id) insert into role_assignments (tenant_id, role_id, member_id) select $1, r.id, '"+p.e.a.outsider.member+"' from r")
	inst := p.installation()
	upd := p.e.a.admin.do("PATCH", "/api/v1/devsecops/installations/"+inst, map[string]any{"addresses": []any{
		map[string]any{"url": "https://console.reparto.internal", "exposure": "internal", "note": "console"},
		map[string]any{"url": "https://www.esempio.test", "exposure": "internet"}}}, http.StatusOK)
	if upd["exposure"] != "internet" || upd["url"] != "https://console.reparto.internal" || len(upd["addresses"].([]any)) != 2 {
		t.Fatalf("vale l'indirizzo più aperto: %v", upd)
	}
	m := p.reach(t)
	b := find(postureList(m, "branches"), p.webApp)
	if b == nil || b["priority"] != "now" || b["total"] != 1.0 {
		t.Fatalf("atteso un ramo che parte dall'applicazione aperta: %v", m)
	}
	in := postureList(b, "reached")
	if len(in) != 1 || postureApp(in[0]) != p.appID || in[0]["priority"] != "now" || !slices.Contains(reachWhy(in[0]), "data") {
		t.Errorf("quella con i dati di persone, raggiunta da lì, è «subito»: %v", in)
	}
	p.e.a.dso.do("POST", posturePath+"/asks", map[string]any{"kind": "reach", "target": p.webApp, "message": "Parti da qui"}, http.StatusCreated)
	mine := p.e.a.outsider.do("GET", reachPath+"?mine=1&scope=all", nil, http.StatusOK)
	if b := find(postureList(mine, "branches"), p.webApp); b == nil || b["ask"].(map[string]any)["message"] != "Parti da qui" || strings.Contains(jsonText(mine), p.appID) {
		t.Errorf("chi ne risponde deve leggere la richiesta, senza le applicazioni altrui: %v", mine)
	}
	if r := p.e.a.dso.do("GET", posturePath+"?scope=all", nil, http.StatusOK)["reach"].(map[string]any); r["now"] != 2.0 {
		t.Errorf("la sintesi conta %v da correggere subito, attese 2", r["now"])
	}
}

func (p *postureEnv) slaDays() string {
	return p.one("select sla_days::text from findings where tenant_id = $1 and id = '" + p.webFindID + "'")
}

// sheet: si scarica ciò che si sa, si rilegge compilato. Prima dice che cosa cambia, e scrive solo con la conferma.
func (p *postureEnv) sheet(t *testing.T) {
	const path = reachPath + "/sheet"
	dso, inst := p.e.a.dso, p.installation()
	exposure := func() string {
		return p.one("select exposure || ' ' || coalesce((select name from platforms pl where pl.id = platform_id), '') from installations where tenant_id = $1 and id = '" + inst + "'")
	}
	before := exposure()
	saved := p.one("select addresses::text from installations where tenant_id = $1 and id = '" + inst + "'")
	level := p.one("select exposure from installations where tenant_id = $1 and id = '" + inst + "'")
	defer func() {
		p.exec(t, "update installations set exposure = '"+level+"', addresses = '"+saved+"'::jsonb, platform_id = (select id from platforms where tenant_id = $1 and name = 'Siti pubblici') where tenant_id = $1 and id = '"+inst+"'")
		p.exec(t, "delete from platforms where tenant_id = $1 and name = 'Fornitore esterno'")
	}()
	p.e.a.viewer.doRaw("GET", path, nil).expect(t, http.StatusForbidden)
	var row map[string]any
	for _, x := range postureList(dso.do("GET", path, nil, http.StatusOK), "items") {
		if x["id"] == inst {
			row = x
		}
	}
	if row == nil || row["application"] == "" || row["platform"] != "Siti pubblici" {
		t.Fatalf("il foglio non porta ciò che si sa già: %v", row)
	}
	row["exposure"], row["platform"] = "restricted", "Fornitore esterno"
	body := map[string]any{"rows": []any{row, map[string]any{"row": 9, "application": "Mai vista", "environment": "prod"}}}
	p.e.a.viewer.doRaw("POST", path, body).expect(t, http.StatusForbidden)
	plan := dso.do("POST", path, body, http.StatusOK)
	if len(postureList(plan, "changes")) != 1 || len(postureList(plan, "problems")) != 1 || len(plan["new_platforms"].([]any)) != 1 || plan["saved"] != false {
		t.Errorf("anteprima: %v", plan)
	}
	if got := exposure(); got != before {
		t.Errorf("l'anteprima ha già scritto: %q invece di %q", got, before)
	}
	// Un'altra organizzazione non riconosce la riga, nemmeno con il codice giusto.
	if other := p.e.b.dso.do("POST", path, body, http.StatusOK); len(postureList(other, "changes")) != 0 {
		t.Errorf("riga di un'altra organizzazione: %v", other)
	}
	body["confirm"] = true
	if done := dso.do("POST", path, body, http.StatusOK); done["saved"] != true {
		t.Errorf("conferma: %v", done)
	}
	if got := exposure(); got != "restricted Fornitore esterno" {
		t.Errorf("dopo la conferma: %q", got)
	}
	if again := dso.do("POST", path, body, http.StatusOK); again["same"] != 1.0 || again["saved"] != false {
		t.Errorf("lo stesso foglio una seconda volta non cambia niente: %v", again)
	}
}

func (p *postureEnv) shield(t *testing.T) {
	dso, today := p.e.a.dso, time.Now().Format(time.DateOnly)
	p.policy(t, map[string]any{"exposed_percent": 50})
	short := p.slaDays()
	plat := p.one("select id::text from platforms where tenant_id = $1")
	body := map[string]any{"name": "Filtro web", "kind": "waf", "mode": "block", "platforms": []string{plat}}
	p.e.a.viewer.doRaw("POST", protectionsPath, body).expect(t, http.StatusForbidden)
	id := dso.do("POST", protectionsPath, body, http.StatusOK)["id"].(string)
	stops := map[string]any{"cve": strings.ToLower(p.sharedCVE), "stops": true, "note": "Regola attiva e provata"}
	dso.doRaw("POST", protectionsPath+"/"+id+"/blocks", map[string]any{"cve": p.sharedCVE, "stops": true}).expect(t, http.StatusUnprocessableEntity)
	dso.do("POST", protectionsPath+"/"+id+"/blocks", stops, http.StatusOK)
	priority := func() string {
		m := p.reach(t)
		x := find(postureList(m, "branches"), p.webApp)
		if x == nil {
			x = find(postureList(m, "others"), p.webApp)
		}
		return x["priority"].(string)
	}
	// Nessuno l'ha provata: non vale ancora.
	if got := priority(); got != "now" || p.slaDays() != short {
		t.Errorf("una protezione mai provata cambia la priorità (%s) o i giorni (%s invece di %s)", got, p.slaDays(), short)
	}
	dso.doRaw("POST", protectionsPath+"/"+id+"/verify", map[string]any{"at": today}).expect(t, http.StatusUnprocessableEntity)
	dso.doRaw("POST", protectionsPath+"/"+id+"/verify", map[string]any{"at": "2099-01-01", "note": "domani"}).expect(t, http.StatusUnprocessableEntity)
	dso.do("POST", protectionsPath+"/"+id+"/verify", map[string]any{"note": "Attacco di prova respinto"}, http.StatusOK)
	long := p.slaDays()
	if got := priority(); got != "soon" || long == short {
		t.Errorf("con la protezione che vale: priorità %s (attesa soon), giorni %s (prima %s)", got, long, short)
	}
	// Un problema già usato in attacchi non se ne avvantaggia.
	p.exec(t, "update findings set kev = true where tenant_id = $1 and id = '"+p.webFindID+"'")
	p.policy(t, map[string]any{"exposed_percent": 50})
	if got := priority(); got != "now" || p.slaDays() != short {
		t.Errorf("già usato in attacchi: priorità %s, giorni %s; attesi now e %s", got, p.slaDays(), short)
	}
	p.exec(t, "update findings set kev = false where tenant_id = $1 and id = '"+p.webFindID+"'")
	p.policy(t, map[string]any{"exposed_percent": 50})
	// La prova scade.
	p.exec(t, "update protections set verified_at = current_date - 181 where tenant_id = $1")
	p.policy(t, map[string]any{"exposed_percent": 50})
	if got := priority(); got != "now" || p.slaDays() != short {
		t.Errorf("con la prova scaduta: priorità %s, giorni %s; attesi now e %s", got, p.slaDays(), short)
	}
	if s := postureList(dso.do("GET", protectionsPath, nil, http.StatusOK), "items")[0]["state"]; s != "expired" {
		t.Errorf("stato %v, atteso expired", s)
	}
	p.e.b.dso.doRaw("POST", protectionsPath+"/"+id+"/verify", map[string]any{"note": "x"}).expect(t, http.StatusNotFound)
	p.e.b.dso.doRaw("DELETE", protectionsPath+"/"+id, nil).expect(t, http.StatusNotFound)
	dso.do("POST", protectionsPath+"/"+id+"/verify", map[string]any{"note": "Riprovata"}, http.StatusOK)
}

// retest: prima un avviso solo a chi l'ha provata, poi uno a tutta la sicurezza. Mai due volte, e da capo dopo una prova.
func (p *postureEnv) retest(t *testing.T) {
	svc, notices := devsecops.Register(engine.New(), nil), func(event string) string {
		return p.one("select count(*)::text from notifications where tenant_id = $1 and payload ->> 'event' = '" + event + "'")
	}
	run := func() {
		t.Helper()
		if _, err := svc.CheckVulnerabilities(t.Context(), p.e.d); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if got := notices("protection_soon"); got != "0" {
		t.Fatalf("una prova appena fatta non si segnala: %s avvisi", got)
	}
	p.exec(t, "update protections set verified_at = current_date - 175 where tenant_id = $1")
	run()
	run()
	if got := notices("protection_soon"); got != "1" {
		t.Errorf("prova in scadenza: %s avvisi, atteso uno solo a chi l'ha provata", got)
	}
	if x := postureList(p.e.a.dso.do("GET", protectionsPath, nil, http.StatusOK), "items")[0]; x["soon"] != true || x["works"] != true {
		t.Errorf("la pagina non dice che la prova sta per scadere: %v", x)
	}
	p.exec(t, "update protections set verified_at = current_date - 181 where tenant_id = $1")
	run()
	ended := notices("protection_ended")
	run()
	if ended == "0" || notices("protection_ended") != ended {
		t.Errorf("prova scaduta: %s avvisi, poi %s", ended, notices("protection_ended"))
	}
	id := p.one("select id::text from protections where tenant_id = $1")
	p.e.a.dso.do("POST", protectionsPath+"/"+id+"/verify", map[string]any{"note": "Riprovata"}, http.StatusOK)
	if got := p.one("select retest_notice from protections where tenant_id = $1"); got != "" {
		t.Errorf("dopo una prova nuova si ricomincia da capo: %q", got)
	}
}

// oneInstallation: una protezione può stare davanti a una sola installazione, senza la piattaforma.
func (p *postureEnv) oneInstallation(t *testing.T) {
	dso, inst := p.e.a.dso, p.installation()
	body := map[string]any{"name": "Accesso", "kind": "access", "mode": "block", "installations": []string{inst}}
	id := dso.do("POST", protectionsPath, body, http.StatusOK)["id"].(string)
	for _, x := range postureList(dso.do("GET", protectionsPath, nil, http.StatusOK), "items") {
		if x["id"] != id {
			continue
		}
		c := x["chosen"].([]any)
		if len(c) != 1 || c[0].(map[string]any)["id"] != inst || c[0].(map[string]any)["application"] == "" || c[0].(map[string]any)["service"] != p.webSvc || x["applications"] != 1.0 {
			t.Errorf("l'installazione scelta non si riconosce: %v", x)
		}
	}
	dso.do("DELETE", protectionsPath+"/"+id, nil, http.StatusOK)
	p.exec(t, "delete from protections where tenant_id = $1 and id = '"+id+"'")
}

func (p *postureEnv) lostShield(t *testing.T) {
	dso := p.e.a.dso
	exc := p.one("select id::text from vuln_exceptions where tenant_id = $1 and id = '" + p.excID + "'")
	// Un rischio accettato fino a fra un anno sull'applicazione protetta.
	p.exec(t, "update vuln_exceptions set status = 'approved', until = current_date + 365, application_id = '"+p.webApp+"' where tenant_id = $1 and id = '"+exc+"'")
	p.exec(t, "update vuln_exception_findings set finding_id = '"+p.webFindID+"' where tenant_id = $1 and exception_id = '"+exc+"'")
	lost := func() any {
		for _, w := range postureList(dso.do("GET", posturePath+"?scope=all", nil, http.StatusOK), "waivers") {
			if w["id"] == exc {
				return w["lost_protection"]
			}
		}
		return nil
	}
	if got := lost(); got != nil {
		t.Fatalf("finché la protezione vale non c'è niente da ridecidere: %v", got)
	}
	dso.do("DELETE", protectionsPath+"/"+p.one("select id::text from protections where tenant_id = $1"), nil, http.StatusOK)
	if got := lost(); got != "Filtro web" {
		t.Errorf("tolta la protezione, il rischio accettato deve tornare da decidere: %v", got)
	}
}

func (p *postureEnv) reachPermissions(t *testing.T) {
	a := p.e.a
	// Chi guida un team vede la sua, senza sapere da quale altra ci si arriva.
	a.outsider.doRaw("GET", reachPath, nil).expect(t, http.StatusForbidden)
	a.outsider.doRaw("GET", protectionsPath, nil).expect(t, http.StatusForbidden)
	a.outsider.doRaw("GET", reachPath+"/missing", nil).expect(t, http.StatusForbidden)
	p.exec(t, "update ext_application set owner_team_id = (select id from org_units where tenant_id = $1 and name = 'Squadra zeta') where tenant_id = $1 and element_id = '"+p.appID+"'")
	p.exec(t, "update ext_application set owner_team_id = null where tenant_id = $1 and element_id = '"+p.webApp+"'")
	r := a.outsider.doRaw("GET", reachPath+"?mine=1&scope=all", nil)
	r.expect(t, http.StatusOK)
	if !strings.Contains(r.body, p.appID) || !strings.Contains(r.body, `"reached"`) || strings.Contains(r.body, p.webApp) {
		t.Errorf("deve vedere la sua e che ci si arriva, non quella degli altri: %s", r.body)
	}
	a.outsider.doRaw("POST", "/api/v1/ai/reach-advice", map[string]any{"application": p.webApp}).expect(t, http.StatusNotFound)
	p.e.b.dso.doRaw("POST", "/api/v1/ai/reach-advice", map[string]any{"application": p.webApp}).expect(t, http.StatusNotFound)
	p.exec(t, "update ext_application set owner_team_id = (select id from org_units where tenant_id = $1 and name = 'Squadra zeta') where tenant_id = $1 and element_id = '"+p.webApp+"'")
}

// declared: dove gira e chi la raggiunge arrivano a ogni rilascio riuscito. Ciò che ha scritto una persona, e ciò che
// farebbe sparire un rischio, aspetta conferma.
func (p *postureEnv) declared(t *testing.T) {
	// L'orologio del server di prova è fermo: i rilasci partono da prima.
	dso, at := p.e.a.dso, time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	send := func(want int, fields map[string]any) {
		t.Helper()
		at = at.Add(time.Minute)
		body := map[string]any{"format": "regia.devsecops/v1", "service": map[string]any{"name": p.webSvc, "repository": "shop/web-zeta-api", "application": p.e.a.appCode},
			"version": "3.0.0", "environment": "collaudo-x", "status": "succeeded", "at": at.Format(time.RFC3339), "external_ref": "r" + at.Format(time.RFC3339)}
		for k, v := range fields {
			body[k] = v
		}
		p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/deployments", body).expect(t, want)
	}
	const from = " from installations i join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id left join platforms pf on pf.id = i.platform_id where i.tenant_id = $1 and e.name = 'collaudo-x'"
	is := func(when, want string) {
		t.Helper()
		if got := p.one("select concat_ws(' ', i.exposure, coalesce(pf.name, '-'), i.url)" + from); got != want {
			t.Errorf("%s: %q, atteso %q", when, got, want)
		}
	}
	waiting := func() []map[string]any {
		t.Helper()
		return postureList(dso.do("GET", reachPath+"/missing?scope=all", nil, http.StatusOK), "differences")
	}
	send(http.StatusUnprocessableEntity, map[string]any{"exposure": "aperta"})
	send(http.StatusUnprocessableEntity, map[string]any{"addresses": []any{map[string]any{"url": "https://x.test", "exposure": "aperta"}}})
	send(http.StatusAccepted, map[string]any{"exposure": "restricted", "platform": "ocp-collaudo", "url": "https://x.collaudo.test"})
	is("il primo rilascio completa, e la piattaforma nasce", "restricted ocp-collaudo https://x.collaudo.test")
	if got := p.one("select kind || from_pipeline::text from platforms where tenant_id = $1 and name = 'ocp-collaudo'"); got != "openshifttrue" {
		t.Errorf("piattaforma nata da un rilascio: %s", got)
	}
	send(http.StatusAccepted, map[string]any{"exposure": "internet"})
	is("più aperta: vale subito", "internet ocp-collaudo https://x.collaudo.test")
	send(http.StatusAccepted, map[string]any{"exposure": "isolated", "at": "2026-11-18T09:00:00Z", "external_ref": "vecchio"})
	send(http.StatusAccepted, map[string]any{"exposure": "isolated", "status": "failed"})
	if w := waiting(); len(w) != 0 {
		t.Errorf("un rilascio vecchio o fallito non dice dove si è: %v", w)
	}
	p.settle(t, send, is, waiting)
	p.sameWithTwoNames(t, send, is)
}

type (
	sendDeploy func(want int, fields map[string]any)
	expectIs   func(when, want string)
)

func (p *postureEnv) settle(t *testing.T, send sendDeploy, is expectIs, waiting func() []map[string]any) {
	const path = reachPath + "/differences"
	dso := p.e.a.dso
	send(http.StatusAccepted, map[string]any{"exposure": "internal"})
	is("meno aperta: aspetta", "internet ocp-collaudo https://x.collaudo.test")
	w := waiting()
	if len(w) != 1 || w[0]["opens"] != false || fmt.Sprint(w[0]["changes"]) != "[map[from:internet gone:false to:internal]]" {
		t.Fatalf("differenza: %v", w)
	}
	item := w[0]["items"].([]any)[0].(map[string]any)["id"]
	body := map[string]any{"key": w[0]["key"], "installations": []any{item}, "accept": false}
	p.e.a.viewer.doRaw("POST", path, body).expect(t, http.StatusForbidden)
	if n := p.e.b.dso.do("POST", path, body, http.StatusOK)["count"]; n != 0.0 {
		t.Errorf("un'altra organizzazione non decide: %v", n)
	}
	if n := dso.do("POST", path, body, http.StatusOK)["count"]; n != 1.0 || len(waiting()) != 0 {
		t.Errorf("tenuta com'è, non si richiede: %v", n)
	}
	send(http.StatusAccepted, map[string]any{"exposure": "internal"})
	if len(waiting()) != 0 {
		t.Error("la stessa cosa ripetuta non riapre la domanda")
	}
	send(http.StatusAccepted, map[string]any{"exposure": "isolated"})
	if n := dso.do("POST", path, body, http.StatusOK)["count"]; n != 0.0 {
		t.Errorf("la pipeline ha detto altro: la risposta di prima non vale: %v", n)
	}
	w = waiting()
	if len(w) != 1 {
		t.Fatalf("una cosa nuova riapre la domanda: %v", w)
	}
	body["key"], body["accept"] = w[0]["key"], true
	dso.do("POST", path, body, http.StatusOK)
	is("accettata", "isolated ocp-collaudo https://x.collaudo.test")
	// Quello che scrive una persona resta, anche se la pipeline la dice più aperta.
	p.e.a.admin.do("PATCH", fmt.Sprintf("/api/v1/devsecops/installations/%v", item), map[string]any{"exposure": "restricted"}, http.StatusOK)
	if len(waiting()) != 0 {
		t.Error("chi scrive a mano ha appena deciso: non gli si richiede")
	}
	send(http.StatusAccepted, map[string]any{"exposure": "internet"})
	is("scritta da una persona", "restricted ocp-collaudo https://x.collaudo.test")
	if w = waiting(); len(w) != 1 || w[0]["opens"] != true {
		t.Fatalf("la pipeline la dice aperta a Internet: %v", w)
	}
	body["key"] = w[0]["key"]
	dso.do("POST", path, body, http.StatusOK)
	is("accettata", "internet ocp-collaudo https://x.collaudo.test")
}

// sameWithTwoNames: la pipeline usa il nome tecnico, le persone il loro. Non deve nascerne una seconda.
func (p *postureEnv) sameWithTwoNames(t *testing.T, send sendDeploy, is expectIs) {
	dso := p.e.a.dso
	id := func(name string) string {
		return p.one("select id::text from platforms where tenant_id = $1 and archived_at is null and name = '" + name + "'")
	}
	dso.do("PUT", platformsPath+"/"+id("ocp-collaudo"), map[string]any{"name": "OpenShift di collaudo", "kind": "openshift"}, http.StatusOK)
	send(http.StatusAccepted, map[string]any{"platform": "OCP-Collaudo"})
	is("rinominata", "internet OpenShift di collaudo https://x.collaudo.test")
	// Una persona dice dove gira e la pipeline usa un nome mai visto: è la stessa, non un'altra.
	item := p.one("select i.id::text from installations i join environments e on e.tenant_id = i.tenant_id and e.id = i.environment_id where i.tenant_id = $1 and e.name = 'collaudo-x'")
	for _, x := range []string{"", id("OpenShift di collaudo")} {
		p.e.a.admin.do("PATCH", "/api/v1/devsecops/installations/"+item, map[string]any{"platform_id": x}, http.StatusOK)
	}
	send(http.StatusAccepted, map[string]any{"platform": "ocp-mi-7"})
	is("scritta da una persona", "internet OpenShift di collaudo https://x.collaudo.test")
	w := postureList(dso.do("GET", reachPath+"/missing?scope=all", nil, http.StatusOK), "differences")
	if len(w) != 1 || w[0]["platform_new"] != true {
		t.Fatalf("nome mai visto: %v", w)
	}
	same := map[string]any{"key": w[0]["key"], "installations": []any{item}, "same": true}
	if n := dso.do("POST", reachPath+"/differences", same, http.StatusOK)["count"]; n != 1.0 {
		t.Errorf("è la stessa: %v", n)
	}
	send(http.StatusAccepted, map[string]any{"platform": "OCP-MI-7"})
	is("chiamata in due modi", "internet OpenShift di collaudo https://x.collaudo.test")
	if n := p.one("select count(*)::text from platforms where tenant_id = $1 and name ilike 'ocp-mi-7'"); n != "0" {
		t.Errorf("è nata una seconda piattaforma: %s", n)
	}
	// Se non l'ha scritta una persona, il passaggio a un'altra vale subito.
	p.one("with u as (update installations set platform_said = 'pipeline' where tenant_id = $1 and id = '" + item + "' returning 1) select count(*)::text from u")
	send(http.StatusAccepted, map[string]any{"platform": "cluster-9"})
	is("passata a un'altra", "internet cluster-9 https://x.collaudo.test")
	merge := platformsPath + "/" + id("cluster-9") + "/merge"
	into := map[string]any{"into": id("OpenShift di collaudo")}
	p.e.a.viewer.doRaw("POST", merge, into).expect(t, http.StatusForbidden)
	p.e.b.dso.doRaw("POST", merge, into).expect(t, http.StatusNotFound)
	dso.doRaw("POST", merge, map[string]any{"into": id("cluster-9")}).expect(t, http.StatusNotFound)
	dso.do("POST", merge, into, http.StatusOK)
	send(http.StatusAccepted, map[string]any{"platform": "cluster-9"})
	is("unite", "internet OpenShift di collaudo https://x.collaudo.test")
	if n := p.one("select count(*)::text from platforms where tenant_id = $1 and archived_at is null and name ilike '%cluster%'"); n != "0" {
		t.Errorf("la piattaforma unita è rinata: %s", n)
	}
}

// advice: una sola domanda breve al modello, con i fatti e senza indirizzi; se il modello rifiuta non si inventa niente.
func (p *postureEnv) advice(t *testing.T) {
	admin, ask := p.e.a.admin, map[string]any{"application": p.webApp}
	model := fmt.Sprintf("scenario:consiglio-%d", time.Now().UnixNano())
	name := strings.TrimPrefix(model, "scenario:")
	p.exec(t, "update installations set url = 'https://segreto.zeta.test', addresses = '[{\"url\": \"https://segreto.zeta.test\", \"exposure\": \"internet\", \"note\": \"\"}]' where tenant_id = $1 and id = '"+p.installation()+"'")
	p.e.a.dso.doRaw("POST", "/api/v1/ai/reach-advice", ask).expect(t, http.StatusConflict)
	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	tier := map[string]any{"provider_id": fake["id"], "model": model}
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "fast": tier, "deep": tier}, http.StatusOK)
	fakeai.Program(name, fakeai.Step{Text: "## Da dove partire\nAggiornare il componente."}, fakeai.Step{Refuse: true, Text: "no"})
	if got := p.e.a.dso.do("POST", "/api/v1/ai/reach-advice", ask, http.StatusOK)["text"].(string); !strings.Contains(got, "Aggiornare il componente") {
		t.Errorf("il consiglio deve arrivare com'è: %q", got)
	}
	reqs := fakeai.Requests(name)
	if len(reqs) != 1 || reqs[0].MaxTokens > 3200 {
		t.Fatalf("una sola chiamata breve: %d, %d token", len(reqs), reqs[0].MaxTokens)
	}
	if sent := reqs[0].Messages[0].Text; !strings.Contains(sent, p.sharedCVE) || strings.Contains(sent, "segreto.zeta") {
		t.Errorf("al modello vanno i fatti, mai gli indirizzi: %s", sent)
	}
	if got := p.e.a.dso.do("POST", "/api/v1/ai/reach-advice", ask, http.StatusOK)["text"]; got != "" {
		t.Errorf("un rifiuto non è un consiglio: %v", got)
	}
}

func (p *postureEnv) reachConfidential(t *testing.T) {
	for _, path := range []string{reachPath + "?scope=all", reachPath + "/missing?scope=all", platformsPath, protectionsPath} {
		body := p.e.a.dso.doRaw("GET", path, nil).body
		for _, m := range append([]string{p.appID, p.svcID}, confVulnsMarkers...) {
			if strings.Contains(body, m) {
				t.Errorf("%s mostra «%s» di un'applicazione riservata", path, m)
			}
		}
	}
}
