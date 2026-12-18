//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Azioni pronte (docs/development/ready-actions.md): cinque azioni che compongono funzioni esistenti.
// Per ognuna: l'anteprima non scrive niente, la conferma applica, chi è responsabile dell'oggetto può e chi
// lo è di un altro riceve 403; sugli oggetti sensibili un delegato crea una proposta e il valore cambia
// solo quando un secondo responsabile approva.

// newActionsEnv è newRespEnv con anche la conformità (le norme).
func newActionsEnv(t *testing.T, members map[string]tenant.MemberInput) *respEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("azp-"+time.Now().Format("150405.000000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Azioni pronte", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	e := &respEnv{t: t, slug: slug, ids: map[string]string{}}
	for name, in := range members {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		id, err := tenant.AddMember(ctx, d, in)
		if err != nil {
			t.Fatal(err)
		}
		e.ids[name] = id
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	t.Cleanup(srv.Close)
	e.base = srv.URL
	e.adm = e.as("admin")
	return e
}

const AP = "/api/v1/ready-actions/"

func sentences(r map[string]any) string {
	var out []string
	for _, s := range asList(r["sentences"]) {
		out = append(out, s.(string))
	}
	return strings.Join(out, " | ")
}

func (e *respEnv) countAudit(action string) int {
	e.t.Helper()
	var n int
	if err := needDB(e.t).Owner.QueryRow(context.Background(), `select count(*) from audit_log l join tenants t on t.id = l.tenant_id where t.slug = $1 and l.action = $2`, e.slug, action).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func versionsOf(u *user, key string) int {
	return len(asList(u.do("GET", "/api/v1/processes/"+key, nil, http.StatusOK)["versions"]))
}

// 1. Domanda nel questionario del mio team.
func TestReadyActionsDemand(t *testing.T) {
	e := newActionsEnv(t, viewers("lead1", "lead2", "nessuno"))
	adm := e.adm
	g1, g2 := e.group("Team uno", "lead1"), e.group("Team due", "lead2")
	tpl := func(name string) map[string]any {
		return map[string]any{"name": name, "sections": []any{map[string]any{"key": "generale", "title": "Generale", "questions": []any{
			map[string]any{"key": "mfa", "label": "MFA attiva?", "type": "yes_no", "required": true},
			map[string]any{"key": "log", "label": "Log centralizzati?", "type": "yes_no"}}}}}
	}
	for _, k := range []string{"quest_uno", "quest_due"} {
		adm.do("PUT", "/api/v1/review-config/templates/"+k+"/draft", map[string]any{"definition": tpl(k)}, http.StatusOK)
		adm.do("POST", "/api/v1/review-config/templates/"+k+"/publish", map[string]any{}, http.StatusOK)
	}
	adm.do("POST", "/api/v1/review-config/teams", map[string]any{"key": "team_uno", "name": "Team uno", "group_id": g1, "lead_id": e.ids["lead1"]}, http.StatusCreated)
	adm.do("POST", "/api/v1/review-config/teams", map[string]any{"key": "team_due", "name": "Team due", "group_id": g2, "lead_id": e.ids["lead2"]}, http.StatusCreated)
	for key, team := range map[string]string{"tipo_uno": "team_uno", "tipo_due": "team_due"} {
		tp := "quest_uno"
		if team == "team_due" {
			tp = "quest_due"
		}
		adm.do("POST", "/api/v1/review-config/types", map[string]any{"key": key, "name": key, "team": team, "scope": "request", "template_key": tp}, http.StatusCreated)
	}
	lead1, lead2, nessuno := e.as("lead1"), e.as("lead2"), e.as("nessuno")
	nVersions := func(u *user, key string) int {
		return len(asList(u.do("GET", "/api/v1/review-config/templates/"+key, nil, http.StatusOK)["versions"]))
	}
	questions := func(key string) []string {
		var out []string
		cur := asObj(adm.do("GET", "/api/v1/review-config/templates/"+key, nil, http.StatusOK)["current"])
		for _, s := range asList(asObj(cur["definition"])["sections"]) {
			for _, q := range asList(asObj(s)["questions"]) {
				out = append(out, asObj(q)["key"].(string))
			}
		}
		return out
	}
	add := map[string]any{"template": "quest_uno", "mode": "add", "label": "I backup sono cifrati?", "type": "yes_no", "required": true}

	// L'anteprima descrive e non scrive: né versioni né bozza.
	v0 := nVersions(lead1, "quest_uno")
	var pre map[string]any
	silent(t, lead1, "anteprima di un'azione pronta", func() {
		pre = lead1.do("POST", AP+"domanda/preview", add, http.StatusOK)
	})
	if pre["applied"] != false || !strings.Contains(sentences(pre), "I backup sono cifrati?") || nVersions(lead1, "quest_uno") != v0 {
		t.Fatalf("anteprima: %v", pre)
	}
	if asObj(adm.do("GET", "/api/v1/review-config/templates/quest_uno", nil, http.StatusOK))["draft"] != nil {
		t.Fatal("l'anteprima ha lasciato una bozza")
	}
	if n := e.countAudit("azione_pronta.domanda"); n != 0 {
		t.Fatalf("l'anteprima ha scritto l'audit: %d", n)
	}

	// Chi guida un altro team o non guida niente riceve 403; la conferma del responsabile applica.
	lead2.do("POST", AP+"domanda/preview", add, http.StatusForbidden)
	lead2.do("POST", AP+"domanda", add, http.StatusForbidden)
	nessuno.do("POST", AP+"domanda", add, http.StatusForbidden)
	done := lead1.do("POST", AP+"domanda", add, http.StatusOK)
	if done["applied"] != true || done["needs_approval"] != false || nVersions(lead1, "quest_uno") != v0+1 {
		t.Fatalf("conferma: %v", done)
	}
	if qs := questions("quest_uno"); len(qs) != 3 || qs[2] != "i_backup_sono_cifrati" {
		t.Fatalf("domande dopo l'aggiunta: %v", qs)
	}
	if nVersions(adm, "quest_due") != 1 {
		t.Fatal("l'altro questionario non deve cambiare")
	}
	if e.countAudit("azione_pronta.domanda") != 1 {
		t.Fatal("manca l'audit dell'azione")
	}

	// Una domanda a scelta, poi si toglie.
	lead1.do("POST", AP+"domanda", map[string]any{"template": "quest_uno", "mode": "add", "label": "Dove sono i dati?", "type": "single", "options": []string{"Italia", "UE", "Fuori UE"}}, http.StatusOK)
	lead1.do("POST", AP+"domanda", map[string]any{"template": "quest_uno", "mode": "add", "label": "Dove?", "type": "single", "options": []string{"Solo una"}}, http.StatusUnprocessableEntity)
	lead1.do("POST", AP+"domanda", map[string]any{"template": "quest_uno", "mode": "remove", "question": "i_backup_sono_cifrati"}, http.StatusOK)
	if qs := questions("quest_uno"); len(qs) != 3 || strings.Contains(strings.Join(qs, ","), "backup") {
		t.Fatalf("domande dopo la rimozione: %v", qs)
	}
	lead1.do("POST", AP+"domanda", map[string]any{"template": "quest_uno", "mode": "remove", "question": "non_esiste"}, http.StatusUnprocessableEntity)

	// Una bozza aperta nel modello blocca l'azione.
	adm.do("PUT", "/api/v1/review-config/templates/quest_uno/draft", map[string]any{"definition": tpl("bozza")}, http.StatusOK)
	if r := lead1.do("POST", AP+"domanda", add, http.StatusUnprocessableEntity); r["code"] != "validation.ready_action.template_draft_open" {
		t.Fatalf("bozza aperta: %v", r)
	}
	// L'amministratore la fa su qualunque modello.
	adm.do("POST", AP+"domanda", map[string]any{"template": "quest_due", "mode": "add", "label": "Nuova?", "type": "text"}, http.StatusOK)
}

// 2 e 5. Campo obbligatorio e passaggio per tornare indietro, sul processo che passa dai quattro occhi
// (ha un passaggio con approvazione).
func TestReadyActionsProcesses(t *testing.T) {
	members := viewers("pm1", "pm2", "pm3", "nessuno")
	members["req"] = tenant.MemberInput{MemberType: "requester", Roles: []string{"requester"}}
	e := newActionsEnv(t, members)
	adm := e.adm
	proc := adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)
	adm.do("POST", "/api/v1/processes", map[string]any{"key": "altro_processo", "name": "Altro processo", "type": proc["type"], "copy_from": "demand_standard"}, http.StatusCreated)
	e.assign("processes", "process", "demand_standard", map[string]any{"member_id": e.ids["pm1"]})
	e.assign("processes", "process", "demand_standard", map[string]any{"member_id": e.ids["pm2"]})
	e.assign("processes", "process", "altro_processo", map[string]any{"member_id": e.ids["pm3"]})
	adm.do("POST", "/api/v1/fields", map[string]any{"key": "cod_budget", "name": "Codice di budget", "data_type": "string"}, http.StatusCreated)
	adm.do("PUT", "/api/v1/fields/cod_budget/types/business_request", map[string]any{}, http.StatusOK)
	pm1, pm2, pm3, nessuno := e.as("pm1"), e.as("pm2"), e.as("pm3"), e.as("nessuno")
	req := e.as("req")
	hasGate := func() bool {
		return strings.Contains(jsonString(asObj(adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)["current"])["gates"]), "richiesto_cod_budget")
	}
	proposals := func(u *user) int {
		return len(asList(u.do("GET", "/api/v1/config-proposals?status=all", nil, http.StatusOK)["items"]))
	}

	// Una richiesta ferma in «Valutazione», già avviata sulla versione 1.
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta ferma"}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	adm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	for _, to := range []string{"Triage", "Valutazione"} {
		adm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	procVersion := func() float64 {
		return adm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["process"].(map[string]any)["version"].(float64)
	}
	pv0 := procVersion()
	if pv0 < 1 {
		t.Fatalf("versione della richiesta: %v", procVersion())
	}
	campo := map[string]any{"process": "demand_standard", "phase": "Triage", "field": "cod_budget"}

	// --- Campo obbligatorio: anteprima senza scrivere, 403 per chi gestisce un altro processo.
	v0 := versionsOf(adm, "demand_standard")
	pre := pm1.do("POST", AP+"campo/preview", campo, http.StatusOK)
	if pre["applied"] != false || pre["needs_approval"] != true || !strings.Contains(sentences(pre), "secondo responsabile") || !strings.Contains(sentences(pre), "Codice di budget") {
		t.Fatalf("anteprima del campo: %v", pre)
	}
	if versionsOf(adm, "demand_standard") != v0 || asObj(adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK))["draft"] != nil || proposals(adm) != 0 {
		t.Fatal("l'anteprima ha scritto qualcosa")
	}
	pm3.do("POST", AP+"campo/preview", campo, http.StatusForbidden)
	pm3.do("POST", AP+"campo", campo, http.StatusForbidden)
	nessuno.do("POST", AP+"campo", campo, http.StatusForbidden)
	pm1.do("POST", AP+"campo", map[string]any{"process": "demand_standard", "phase": "Inesistente", "field": "cod_budget"}, http.StatusUnprocessableEntity)
	pm1.do("POST", AP+"campo", map[string]any{"process": "demand_standard", "phase": "Triage", "field": "nessun_campo"}, http.StatusUnprocessableEntity)

	// --- Conferma di un delegato: nasce una proposta, la versione in vigore non cambia; la approva il secondo responsabile.
	prop := pm1.do("POST", AP+"campo", campo, http.StatusOK)
	pid, _ := prop["proposal_id"].(string)
	if prop["applied"] != true || prop["needs_approval"] != true || pid == "" || !strings.Contains(sentences(prop), "proposta") {
		t.Fatalf("conferma del delegato: %v", prop)
	}
	if hasGate() || versionsOf(adm, "demand_standard") != v0+1 { // la bozza c'è, la versione in vigore no
		t.Fatalf("prima dell'approvazione il processo in vigore non cambia (gate %v)", hasGate())
	}
	pm1.do("POST", "/api/v1/config-proposals/"+pid+"/approve", nil, http.StatusForbidden)
	pm2.do("POST", "/api/v1/config-proposals/"+pid+"/approve", nil, http.StatusOK)
	if !hasGate() {
		t.Fatal("dopo l'approvazione il controllo del campo deve essere in vigore")
	}
	// Il controllo funziona davvero: senza il codice di budget non si entra in «Triage».
	br2 := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Senza budget"}, http.StatusCreated)
	adm.do("POST", "/api/v1/elements/"+br2["id"].(string)+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	adm.do("POST", "/api/v1/elements/"+br2["id"].(string)+"/transitions", map[string]any{"to": "Triage"}, http.StatusUnprocessableEntity)
	if e.countAudit("azione_pronta.campo") != 1 {
		t.Fatalf("audit del campo: %d", e.countAudit("azione_pronta.campo"))
	}

	// --- Passaggio per tornare indietro: da «Valutazione» a «Triage».
	back := map[string]any{"process": "demand_standard", "from": "Valutazione", "to": "Triage", "roles": []string{"demand_manager"}}
	vb := versionsOf(adm, "demand_standard")
	pre = adm.do("POST", AP+"indietro/preview", back, http.StatusOK)
	if pre["needs_approval"] != false || asObj(pre["data"])["moved"] != float64(2) || !strings.Contains(sentences(pre), "1 richiesta ferma in «Valutazione»") {
		t.Fatalf("anteprima dello spostamento: %v", pre)
	}
	if versionsOf(adm, "demand_standard") != vb || procVersion() != pv0 {
		t.Fatal("l'anteprima ha cambiato il processo o spostato la richiesta")
	}
	pm3.do("POST", AP+"indietro", back, http.StatusForbidden)
	adm.do("POST", AP+"indietro", map[string]any{"process": "demand_standard", "from": "Valutazione", "to": "Valutazione"}, http.StatusUnprocessableEntity)
	adm.do("POST", AP+"indietro", map[string]any{"process": "demand_standard", "from": "Valutazione", "to": "Triage", "roles": []string{"ruolo_che_non_c_e"}}, http.StatusUnprocessableEntity)
	// L'amministratore applica subito (audit «senza seconda approvazione») e la richiesta ferma passa alla versione nuova.
	done := adm.do("POST", AP+"indietro", back, http.StatusOK)
	if done["applied"] != true || done["needs_approval"] != false || versionsOf(adm, "demand_standard") != vb+1 || procVersion() != float64(vb+1) {
		t.Fatalf("passaggio indietro: %v (versione della richiesta %v)", done, procVersion())
	}
	// La richiesta può davvero tornare indietro con il passaggio nuovo.
	adm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	// Il passaggio c'è già: rifiutato. Un'altra bozza aperta blocca.
	adm.do("POST", AP+"indietro", back, http.StatusUnprocessableEntity)
	cur := adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)["current"]
	adm.do("PUT", "/api/v1/processes/demand_standard/draft", map[string]any{"definition": cur}, http.StatusOK)
	if r := pm1.do("POST", AP+"indietro", map[string]any{"process": "demand_standard", "from": "Sospesa", "to": "Bozza"}, http.StatusUnprocessableEntity); r["code"] != "validation.ready_action.draft_open" {
		t.Fatalf("bozza aperta: %v", r)
	}
	if e.countAudit("azione_pronta.indietro") != 1 {
		t.Fatalf("audit del passaggio: %d", e.countAudit("azione_pronta.indietro"))
	}
}

// 3. Giorni di SLA per una gravità (DevSecOps: area intera).
func TestReadyActionsSLA(t *testing.T) {
	e := newActionsEnv(t, viewers("sec", "nessuno"))
	adm := e.adm
	e.assign("devsecops", "", "", map[string]any{"member_id": e.ids["sec"]})
	sec, nessuno := e.as("sec"), e.as("nessuno")
	const V = "/api/v1/devsecops/vuln/config"
	days := func(sev, crit string) float64 {
		m := asObj(asObj(adm.do("GET", V, nil, http.StatusOK)["policy"])["matrix"])
		return asObj(m[sev])[crit].(float64)
	}
	was := days("high", "critical")
	in := map[string]any{"severity": "high", "days": 2, "criticality": "critical"}

	pre := sec.do("POST", AP+"sla/preview", in, http.StatusOK)
	if pre["applied"] != false || !strings.Contains(sentences(pre), "2 giorni") || days("high", "critical") != was {
		t.Fatalf("anteprima: %v", pre)
	}
	if _, ok := asObj(pre["data"])["changed"].(float64); !ok {
		t.Fatalf("l'anteprima deve dire quante vulnerabilità cambiano: %v", pre["data"])
	}
	nessuno.do("POST", AP+"sla", in, http.StatusForbidden)
	sec.do("POST", AP+"sla", map[string]any{"severity": "high", "days": 0}, http.StatusUnprocessableEntity)
	sec.do("POST", AP+"sla", map[string]any{"severity": "enorme", "days": 3}, http.StatusUnprocessableEntity)
	done := sec.do("POST", AP+"sla", in, http.StatusOK)
	if done["applied"] != true || done["needs_approval"] != false || days("high", "critical") != 2 || days("high", "high") == 2 {
		t.Fatalf("conferma: %v", done)
	}
	// Senza criticità: vale per tutte.
	adm.do("POST", AP+"sla", map[string]any{"severity": "low", "days": 100}, http.StatusOK)
	if days("low", "medium") != 100 || days("low", "none") != 100 {
		t.Fatal("la gravità senza criticità deve valere per tutte")
	}
	if e.countAudit("azione_pronta.sla") != 2 {
		t.Fatalf("audit: %d", e.countAudit("azione_pronta.sla"))
	}
}

// 4. «Questa norma vale anche per l'applicazione Y»: voce sensibile, un delegato propone e un secondo approva.
func TestReadyActionsRegulation(t *testing.T) {
	e := newActionsEnv(t, map[string]tenant.MemberInput{
		"co1": {Roles: []string{"compliance_officer"}}, "co2": {Roles: []string{"compliance_officer"}}, "nessuno": {Roles: []string{"viewer"}}})
	adm := e.adm
	adm.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"PAY;Pagamenti;alta;no;finanziari;Payments;Area clienti\nFE;Vetrina;media;no;pubblici;Vetrina;Area clienti\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range asList(adm.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[asObj(a)["code"].(string)] = asObj(a)["id"].(string)
	}
	co := e.as("co1")
	co.do("POST", "/api/v1/grc/starters/dora", map[string]any{"enable": true}, http.StatusCreated)
	var req string
	for _, it := range asList(adm.do("GET", "/api/v1/grc/frameworks/dora/coverage", nil, http.StatusOK)["items"]) {
		if asObj(it)["ref"] == "Art. 45" {
			req = asObj(it)["id"].(string)
		}
	}
	co1, co2, nessuno := e.as("co1"), e.as("co2"), e.as("nessuno")
	decisions := func() []any {
		return asList(adm.do("GET", "/api/v1/grc/requirements/"+req, nil, http.StatusOK)["decisions"])
	}
	in := map[string]any{"requirement": req, "application": apps["PAY"]}

	// L'anteprima dice che serve un secondo responsabile e non scrive né decisioni né proposte.
	pre := co1.do("POST", AP+"norma/preview", in, http.StatusOK)
	if pre["applied"] != false || pre["needs_approval"] != true || !strings.Contains(sentences(pre), "secondo responsabile") || !strings.Contains(sentences(pre), "Pagamenti") {
		t.Fatalf("anteprima: %v", pre)
	}
	if len(decisions()) != 0 || len(asList(adm.do("GET", "/api/v1/config-proposals?status=all", nil, http.StatusOK)["items"])) != 0 {
		t.Fatal("l'anteprima ha scritto")
	}
	nessuno.do("POST", AP+"norma", in, http.StatusForbidden)

	// La conferma di un delegato diventa una proposta: il valore cambia solo dopo il secondo responsabile.
	prop := co1.do("POST", AP+"norma", in, http.StatusOK)
	pid, _ := prop["proposal_id"].(string)
	if prop["needs_approval"] != true || pid == "" || len(decisions()) != 0 {
		t.Fatalf("proposta: %v", prop)
	}
	var link bool
	for _, l := range asList(prop["links"]) {
		link = link || (asObj(l)["kind"] == "proposal" && asObj(l)["key"] == pid)
	}
	if !link {
		t.Fatalf("manca il link alla proposta: %v", prop["links"])
	}
	co1.do("POST", "/api/v1/config-proposals/"+pid+"/approve", nil, http.StatusForbidden)
	co2.do("POST", "/api/v1/config-proposals/"+pid+"/approve", nil, http.StatusOK)
	ds := decisions()
	if len(ds) != 1 || asObj(asObj(ds[0])["scope"])["kind"] != "application" || asObj(ds[0])["status"] != "applicable" {
		t.Fatalf("decisione dopo l'approvazione: %v", ds)
	}
	// Già applicabile: rifiutato. Un'altra applicazione, da parte dell'amministratore, vale subito e tiene la prima.
	co1.do("POST", AP+"norma", in, http.StatusUnprocessableEntity)
	done := adm.do("POST", AP+"norma", map[string]any{"requirement": req, "application": apps["FE"]}, http.StatusOK)
	if done["needs_approval"] != false || asObj(done["data"])["kept"] != float64(1) || len(decisions()) != 2 {
		t.Fatalf("amministratore: %v / %d decisioni", done, len(decisions()))
	}
	// L'audit lo scrivono la proposta e la conferma dell'amministratore: non l'anteprima né i rifiuti.
	if n := e.countAudit("azione_pronta.norma"); n != 2 {
		t.Fatalf("audit: %d", n)
	}
}
