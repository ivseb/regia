//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/sectest"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Test di sicurezza pianificati: il ciclo (richiesto, in preparazione, pianificato, in esecuzione, concluso), la lista
// di preparazione che blocca l'avvio, i rilievi in blocco con i requisiti che smentiscono, la verifica in blocco dei
// requisiti coperti (con anteprima, rilievi che respingono, separazione dei compiti, un audit solo), le azioni in blocco
// accetta e realizzato, la regola «Test di sicurezza fatto» del gate e le scadenze secondo la criticità.
func TestSecurityTest(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sec-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Test di sicurezza", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, sectest.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string, in tenant.MemberInput) {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	add("req", tenant.MemberInput{MemberType: "requester", Roles: []string{"requester"}})
	add("dm", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	add("sponsor", tenant.MemberInput{Roles: []string{"viewer"}})
	add("lead", tenant.MemberInput{Roles: []string{"viewer", "assessor"}})
	add("lettore", tenant.MemberInput{Roles: []string{"viewer"}})

	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Reviews: rev, Requirements: rq, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, req, man, sponsor, lead, reader := u("admin"), u("req"), u("dm"), u("sponsor"), u("lead"), u("lettore")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// --- Applicazioni: FE (criticità alta, team Web) e REP (bassa), una richiesta con un impatto su ciascuna.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": lead.member}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"FE;Frontend area clienti;alta;sì;personali;Web;Area clienti\n" +
		"REP;Reportistica;bassa;no;aggregati;Web;Area clienti\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[obj(a)["code"].(string)] = obj(a)["id"].(string)
	}
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Area clienti con pagamenti", "sponsor_id": sponsor.member}, http.StatusCreated)
	brKey, brID := br["key"].(string), br["id"].(string)
	impactKeys := map[string]string{}
	for _, code := range []string{"FE", "REP"} {
		im := man.do("POST", "/api/v1/demand/requests/"+brKey+"/impacts", map[string]any{"application_id": apps[code], "estimate_effort_days": 10}, http.StatusCreated)
		impactKeys[code] = im["key"].(string)
	}
	move := func(u *user, id, to string, status int, comment ...string) map[string]any {
		body := map[string]any{"to": to}
		if len(comment) > 0 {
			body["comment"] = comment[0]
		}
		return u.do("POST", "/api/v1/elements/"+id+"/transitions", body, status)
	}
	move(req, brID, "Inviata", http.StatusOK)
	move(man, brID, "Triage", http.StatusOK)
	move(man, brID, "Valutazione", http.StatusOK)
	matrix := func(u *user) map[string]any {
		return u.do("GET", "/api/v1/elements/"+brKey+"/requirements", nil, http.StatusOK)
	}
	// feCell è lo stato della cella del frontend per ogni requisito (colonna dell'impatto FE).
	feCol := func(m map[string]any) int {
		for i, c := range list(m["columns"]) {
			if obj(c)["impact_key"] == impactKeys["FE"] {
				return i
			}
		}
		t.Fatalf("colonna del frontend assente: %v", m["columns"])
		return -1
	}
	feCells := func() (status map[string]string) {
		m := matrix(man)
		col := feCol(m)
		status = map[string]string{}
		for _, r := range list(m["rows"]) {
			x := obj(r)
			if cs := list(x["cells"]); col < len(cs) && cs[col] != nil {
				status[x["key"].(string)] = obj(cs[col])["status"].(string)
			}
		}
		return status
	}
	feReqs := []string{} // requisiti di applicazione del frontend
	for _, r := range list(matrix(man)["rows"]) {
		if x := obj(r); x["scope"] == "application" && x["impact_key"] == impactKeys["FE"] {
			feReqs = append(feReqs, x["key"].(string))
		}
	}
	if len(feReqs) < 3 {
		t.Fatalf("requisiti del frontend: %v", matrix(man))
	}

	// --- Azioni in blocco: accetta (solo chi ne è responsabile) e realizzato (con anteprima).
	filterFE := map[string]any{"applications": []string{"FE"}}
	bulk := func(u *user, action string, dry bool, status int) map[string]any {
		return u.do("POST", "/api/v1/elements/"+brKey+"/requirements/bulk", map[string]any{"action": action, "filter": filterFE, "dry_run": dry}, status)
	}
	req.do("POST", "/api/v1/elements/"+brKey+"/requirements/bulk", map[string]any{"action": "boh"}, http.StatusUnprocessableEntity)
	pv := bulk(lead, "accept", true, http.StatusOK)
	acc := bulk(lead, "accept", false, http.StatusOK)
	if pv["dry_run"] != true || acc["dry_run"] != false || len(list(acc["done"])) == 0 || len(list(pv["done"])) != len(list(acc["done"])) ||
		len(list(pv["skipped"])) != len(list(acc["skipped"])) {
		t.Fatalf("accetta in blocco: anteprima %v, esito %v", pv, acc)
	}
	if again := bulk(lead, "accept", false, http.StatusOK); len(list(again["done"])) != 0 {
		t.Fatalf("accetta ripetuto: %v", again)
	}
	rd := bulk(lead, "ready", false, http.StatusOK)
	if len(list(rd["done"])) == 0 {
		t.Fatalf("realizzato in blocco: %v", rd)
	}
	for _, c := range list(rd["skipped"]) {
		if obj(c)["reason"] == "" {
			t.Fatalf("una riga lasciata fuori senza motivo: %v", c)
		}
	}
	toVerify := 0
	for _, st := range feCells() {
		if st == "to_verify" {
			toVerify++
		}
	}
	if toVerify == 0 {
		t.Fatalf("nessuna cella da verificare dopo «realizzato»: %v", feCells())
	}

	// --- Un test di sicurezza si richiede, ma non da chi legge soltanto.
	reader.do("POST", "/api/v1/security-tests", map[string]any{"kind": "pentest", "applications": []string{"FE"}}, http.StatusForbidden)
	admin.do("POST", "/api/v1/security-tests", map[string]any{"kind": "pentest"}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/security-tests", map[string]any{"kind": "boh", "applications": []string{"FE"}}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/security-tests", map[string]any{"kind": "pentest", "applications": []string{"FE"},
		"window_from": "2026-12-20", "window_to": "2026-12-10"}, http.StatusUnprocessableEntity)
	created := admin.do("POST", "/api/v1/security-tests", map[string]any{"kind": "pentest", "applications": []string{"FE"}, "versions": map[string]string{"FE": "2.4.0"},
		"provider": "Fornitore di prova", "external_ref": "PT-2026-14", "window_from": "2026-12-14", "window_to": "2026-12-18", "scope": "Area clienti e API"}, http.StatusCreated)
	key, id := created["key"].(string), created["id"].(string)
	if !strings.HasPrefix(key, "PT-") || created["state"] != "Richiesto" || created["stage"] != "requested" || len(list(created["applications"])) != 1 {
		t.Fatalf("test creato: %v", created)
	}
	admin.do("POST", "/api/v1/security-tests", map[string]any{"kind": "audit", "applications": []string{"REP"}, "external_ref": "pt-2026-14"}, http.StatusUnprocessableEntity)
	if l := list(admin.do("GET", "/api/v1/security-tests?application=FE", nil, http.StatusOK)["items"]); len(l) != 1 {
		t.Fatalf("elenco: %v", l)
	}

	// --- Preparazione: la lista nasce all'ingresso e blocca l'avvio finché ci sono voci aperte.
	move(admin, id, "In preparazione", http.StatusOK)
	items := list(admin.do("GET", "/api/v1/security-tests/"+key+"/checklist", nil, http.StatusOK)["items"])
	if len(items) < 3 {
		t.Fatalf("lista di preparazione: %v", items)
	}
	move(admin, id, "In esecuzione", http.StatusUnprocessableEntity)
	for _, it := range items {
		n := obj(it)["ordinal"].(float64)
		admin.do("PUT", "/api/v1/security-tests/"+key+"/checklist/"+strconv.Itoa(int(n)), map[string]any{"done": true}, http.StatusOK)
	}
	admin.do("POST", "/api/v1/security-tests/"+key+"/checklist", map[string]any{"item": "Avvisare il centro operativo"}, http.StatusCreated)
	move(admin, id, "In esecuzione", http.StatusUnprocessableEntity) // la voce nuova è aperta
	admin.do("PUT", "/api/v1/security-tests/"+key+"/checklist/"+strconv.Itoa(len(items)+1), map[string]any{"done": true}, http.StatusOK)
	move(admin, id, "Pianificato", http.StatusOK)
	move(admin, id, "In esecuzione", http.StatusOK)

	// --- Rilievi in blocco: vulnerabilità collegate al test e ai requisiti che smentiscono.
	reader.do("POST", "/api/v1/security-tests/"+key+"/findings", []any{map[string]any{"title": "X", "severity": "high"}}, http.StatusForbidden)
	admin.do("POST", "/api/v1/security-tests/"+key+"/findings", []any{map[string]any{"title": "Senza gravità"}}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/security-tests/"+key+"/findings", []any{map[string]any{"title": "Su un'altra applicazione", "severity": "low", "application": "REP"}}, http.StatusUnprocessableEntity)
	fr := admin.do("POST", "/api/v1/security-tests/"+key+"/findings", []any{
		map[string]any{"title": "Sessione non invalidata al logout", "severity": "high", "description": "Il token resta valido dopo l'uscita.", "requirements": []string{feReqs[0]}},
		map[string]any{"title": "Intestazioni di sicurezza mancanti", "severity": "low"},
	}, http.StatusCreated)
	fl := list(fr["findings"])
	if fr["created"] != 2.0 || len(fl) != 2 || obj(fl[0])["reference"] != "PT-2026-14-F01" || obj(fl[1])["reference"] != "PT-2026-14-F02" {
		t.Fatalf("rilievi in blocco: %v", fr)
	}
	// Sono vulnerabilità manuali come le altre: la regola «vulnerabilities» non le conta, quella del test sì.
	var manual int
	if err := d.Owner.QueryRow(ctx, `select count(*) from findings where tenant_id = $1 and security_test_element_id = $2 and source like 'manual:%'`, ten.TenantID, id).Scan(&manual); err != nil || manual != 2 {
		t.Fatalf("rilievi manuali collegati al test: %d %v", manual, err)
	}

	// --- Concludere chiede l'esito; la verifica in blocco solo a test concluso e non fallito.
	verify := func(u *user, body map[string]any, status int) map[string]any {
		return u.do("POST", "/api/v1/security-tests/"+key+"/verify", body, status)
	}
	verify(admin, map[string]any{"dry_run": true, "methods": []string{"manual", "evidence"}}, http.StatusUnprocessableEntity) // non concluso
	move(admin, id, "Concluso", http.StatusUnprocessableEntity)                                                               // manca l'esito
	admin.do("PATCH", "/api/v1/security-tests/"+key, map[string]any{"outcome": "boh"}, http.StatusUnprocessableEntity)
	admin.do("PATCH", "/api/v1/security-tests/"+key, map[string]any{"outcome": "passed_with_findings", "report_url": "https://esempio.test/rapporto.pdf"}, http.StatusOK)
	move(admin, id, "Concluso", http.StatusOK)
	setOutcome := func(o string) {
		if _, err := d.Owner.Exec(ctx, `update ext_security_test set outcome = $2 where tenant_id = $1 and element_id = $3`, ten.TenantID, o, id); err != nil {
			t.Fatal(err)
		}
	}
	setOutcome("failed")
	verify(admin, map[string]any{"dry_run": true, "methods": []string{"manual", "evidence"}}, http.StatusUnprocessableEntity) // esito non superato
	setOutcome("passed_with_findings")
	reader.do("PATCH", "/api/v1/security-tests/"+key, map[string]any{"scope": "x"}, http.StatusForbidden)
	admin.do("PATCH", "/api/v1/security-tests/"+key, map[string]any{"kind": "audit"}, http.StatusUnprocessableEntity) // concluso: non cambia

	// --- Verifica in blocco: anteprima, poi esito; il requisito del rilievo resta aperto.
	if r := reader.do("POST", "/api/v1/security-tests/"+key+"/verify", map[string]any{"dry_run": true, "methods": []string{"manual", "evidence"}}, http.StatusOK); len(list(r["verified"])) != 0 {
		t.Fatalf("chi legge soltanto verificherebbe: %v", r)
	}
	body := map[string]any{"methods": []string{"manual", "evidence"}, "applications": []string{"FE"}}
	body["dry_run"] = true
	vp := verify(admin, body, http.StatusOK)
	if vp["dry_run"] != true || len(list(vp["verified"])) == 0 || len(list(vp["rejected"])) != 1 || obj(list(vp["rejected"])[0])["finding"] != "PT-2026-14-F01" ||
		!strings.Contains(vp["message"].(string), "PT-2026-14-F01") {
		t.Fatalf("anteprima della verifica in blocco: %v", vp)
	}
	var n int
	if err := d.Owner.QueryRow(ctx, `select count(*) from requirement_verifications where tenant_id = $1 and collector = 'security_test'`, ten.TenantID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("l'anteprima ha scritto %d verifiche (%v)", n, err)
	}
	body["dry_run"] = false
	vr := verify(admin, body, http.StatusOK)
	if len(list(vr["verified"])) != len(list(vp["verified"])) || len(list(vr["rejected"])) != 1 {
		t.Fatalf("verifica in blocco: anteprima %v, esito %v", vp, vr)
	}
	if err := d.Owner.QueryRow(ctx, `select count(*) from requirement_verifications where tenant_id = $1 and collector = 'security_test' and outcome = 'verified' and evidence_element_id = $2`,
		ten.TenantID, id).Scan(&n); err != nil || n != len(list(vr["verified"])) {
		t.Fatalf("verifiche registrate: %d (%v)", n, err)
	}
	var audits int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'requirement.bulk_verified'`, ten.TenantID).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("audit della verifica in blocco: %d (%v)", audits, err)
	}
	verified, open := 0, 0
	for _, st := range feCells() {
		switch st {
		case "verified":
			verified++
		case "open", "to_verify":
			open++
		}
	}
	if verified != len(list(vr["verified"])) || open == 0 {
		t.Fatalf("matrice dopo la verifica: %d verificate, %d aperte: %v", verified, open, feCells())
	}
	// Ripetuta: niente da chiudere e il rifiuto già scritto non si ripete.
	rep := verify(admin, body, http.StatusOK)
	if len(list(rep["verified"])) != 0 {
		t.Fatalf("verifica ripetuta: %v", rep)
	}
	var rejected int
	if err := d.Owner.QueryRow(ctx, `select count(*) from requirement_verifications where tenant_id = $1 and collector = 'security_test' and outcome = 'rejected'`, ten.TenantID).Scan(&rejected); err != nil || rejected != 1 {
		t.Fatalf("rifiuti registrati: %d (%v)", rejected, err)
	}
	// Separazione dei compiti: chi ha realizzato le celle non le verifica, e chi non è né responsabile del test né verificatore è escluso.
	if r := verify(lead, map[string]any{"dry_run": true, "methods": []string{"manual", "evidence"}}, http.StatusOK); len(list(r["verified"])) != 0 {
		t.Fatalf("chi non è verificatore ha verificato: %v", r)
	}
	// Chi sta fuori dall'ambito del test non riceve niente: REP non è nel test.
	if r := verify(admin, map[string]any{"dry_run": true, "methods": []string{"manual"}, "applications": []string{"REP"}}, http.StatusUnprocessableEntity); r["code"] == nil && r["detail"] == nil {
		t.Fatalf("applicazione fuori dal test: %v", r)
	}

	// --- Regola del gate «Test di sicurezza fatto».
	rule := func(params map[string]any) []any {
		return []any{map[string]any{"kind": "security_test", "enabled": true, "level": "block", "params": params}}
	}
	gate := func(app string, params map[string]any, status int) map[string]any {
		return admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": app, "environment": "prod", "request": brKey,
			"policy": map[string]any{"mode": "block", "rules": rule(params), "override_enabled": false, "override_hours": 24}}, status)
	}
	gate("FE", map[string]any{"kinds": []string{"boh"}}, http.StatusUnprocessableEntity)
	g := gate("FE", map[string]any{}, http.StatusOK)
	if g["result"] != "fail" || !strings.Contains(jsonString(g["reasons"]), "ha 1 rilievo alto aperto") {
		t.Fatalf("gate con un rilievo alto aperto: %v", g)
	}
	if g := gate("FE", map[string]any{"block_on": []string{"critical"}}, http.StatusOK); g["result"] != "pass" {
		t.Fatalf("gate che blocca solo i critici: %v", g)
	}
	if g := gate("REP", map[string]any{}, http.StatusOK); g["result"] != "fail" || !strings.Contains(jsonString(g["reasons"]), "Nessun pentest concluso per") {
		t.Fatalf("gate senza test: %v", g)
	}
	if g := gate("REP", map[string]any{"when": "type: Applicazione criticality: critica"}, http.StatusOK); g["result"] != "pass" {
		t.Fatalf("gate con condizione non vera: %v", g)
	}

	// --- Cadenza: scadenze per criticità, test già prenotati, avviso una sola volta.
	admin.do("PUT", "/api/v1/security-tests/config", map[string]any{"cadence": []any{map[string]any{"kind": "pentest", "criticality": "high", "months": 12}}}, http.StatusOK)
	reader.do("PUT", "/api/v1/security-tests/config", map[string]any{"due_days_before": 3}, http.StatusForbidden)
	admin.do("PUT", "/api/v1/security-tests/config", map[string]any{"cadence": []any{map[string]any{"kind": "pentest", "criticality": "high", "months": 500}}}, http.StatusUnprocessableEntity)
	dueFE := func() map[string]any {
		for _, it := range list(admin.do("GET", "/api/v1/security-tests/due?within=60", nil, http.StatusOK)["items"]) {
			if obj(obj(it)["application"])["code"] == "FE" {
				return obj(it)
			}
		}
		return nil
	}
	setConcluded := func(ago string) {
		if _, err := d.Owner.Exec(ctx, `update ext_security_test set concluded_at = now() - $2::interval where tenant_id = $1 and element_id = $3`, ten.TenantID, ago, id); err != nil {
			t.Fatal(err)
		}
	}
	if x := dueFE(); x != nil { // in regola: non compare tra le scadenze
		t.Fatalf("test appena concluso: %v", x)
	}
	setConcluded("11 months 20 days")
	if x := dueFE(); x == nil || x["status"] != "due_soon" {
		t.Fatalf("test concluso 11 mesi e 20 giorni fa: %v", x)
	}
	r1, err := apiSrv.Sectest().CheckCadence(ctx, d)
	if err != nil || r1.Notices == 0 {
		t.Fatalf("avvisi della cadenza: %+v %v", r1, err)
	}
	if r2, err := apiSrv.Sectest().CheckCadence(ctx, d); err != nil || r2.Notices != 0 {
		t.Fatalf("l'avviso non si ripete: %+v %v", r2, err)
	}
	setConcluded("14 months")
	if x := dueFE(); x == nil || x["status"] != "overdue" {
		t.Fatalf("test concluso 14 mesi fa: %v", x)
	}
	// L'indicatore «Pentest scaduti» del pacchetto di partenza conta la stessa scadenza (misura overdue_security_tests).
	admin.do("POST", "/api/v1/indicators/starter", nil, http.StatusOK)
	pi := admin.do("POST", "/api/v1/indicators/pentest_scaduti/compute", nil, http.StatusOK)
	if c := obj(pi["current"]); c["numerator"] != 1.0 || c["denominator"].(float64) < 1 || c["status"] == "nodata" {
		t.Fatalf("indicatore dei pentest scaduti: %v", pi["current"])
	}
	// La stessa scadenza è nella coda unica (Scadenze), in ritardo, e si apre sull'applicazione.
	queueFE := func() map[string]any {
		for _, it := range list(admin.do("GET", "/api/v1/deadlines?kind=pentest", nil, http.StatusOK)["items"]) {
			if obj(it)["application"] == obj(dueFE()["application"])["key"] {
				return obj(it)
			}
		}
		return nil
	}
	if x := queueFE(); x == nil || x["status"] != "late" || x["ref"] != x["application"] || x["class_key"] != "pentest" {
		t.Fatalf("pentest scaduto nella coda delle scadenze: %v", x)
	}
	if g := gate("FE", map[string]any{"block_on": []string{"critical"}}, http.StatusOK); g["result"] != "fail" || !strings.Contains(jsonString(g["reasons"]), "è scaduto") {
		t.Fatalf("gate con il test scaduto: %v", g)
	}
	booked := admin.do("POST", "/api/v1/security-tests/book", map[string]any{"application": "FE", "kind": "pentest"}, http.StatusCreated)
	if booked["stage"] != "requested" || !strings.HasPrefix(booked["key"].(string), "PT-") {
		t.Fatalf("prenotazione: %v", booked)
	}
	admin.do("POST", "/api/v1/security-tests/book", map[string]any{"application": "FE", "kind": "pentest"}, http.StatusUnprocessableEntity)
	if x := dueFE(); x == nil || x["booked"] == nil {
		t.Fatalf("scadenza con il test prenotato: %v", x)
	}
	if x := queueFE(); x == nil || x["ref"] != booked["key"] {
		t.Fatalf("nella coda la scadenza si apre sul test prenotato: %v", x)
	}

	// Un'applicazione che diventa riservata esce dal test per chi non la vede: né nome né chiave.
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		if obj(a)["code"] != "FE" {
			continue
		}
		if body := reader.doRaw("GET", "/api/v1/security-tests", nil).body; !strings.Contains(body, obj(a)["key"].(string)) {
			t.Fatalf("il test non cita l'applicazione: %s", body)
		}
		admin.do("PUT", "/api/v1/elements/"+obj(a)["id"].(string)+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)
		if r := reader.doRaw("GET", "/api/v1/security-tests", nil); r.status != http.StatusOK || strings.Contains(r.body, obj(a)["key"].(string)) {
			t.Fatalf("il test mostra un'applicazione riservata: %d %s", r.status, r.body)
		}
	}
}
