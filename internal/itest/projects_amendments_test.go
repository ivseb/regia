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

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Progetti e fornitori:
//   - Il piano lo cambia chi ne è responsabile (PM, PMO, delega sul processo, projects.plan) e
//     chi ha element.write con un ruolo sul progetto; i SAL li decidono solo PM, PMO e projects.plan;
//   - SAL e deliverable accettati per errore si correggono, con il motivo, l'audit e l'avviso;
//   - Il PM invita il contatto del fornitore, che entra senza ruoli d'organizzazione;
//   - La scadenza del progetto;
//   - La richiesta segue il progetto (esecuzione, chiusura) e la Panoramica dice cosa non torna;
//   - «Collega una richiesta» propone le richieste approvate senza progetto.
type correctionsEnv struct {
	t     *testing.T
	users map[string]*user
	run   func(fn func(tx pgx.Tx) error) error
}

func TestProjectsAmendments(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("prr-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Rettifiche", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	for name, roles := range map[string][]string{
		"pm": {"viewer"}, "pmo": {"viewer"}, "dev": {"editor"}, "sponsor": {"editor"}, "tester": {"tester"},
		"ufficio": {"viewer"}, "portfolio": {"portfolio_manager"}, "procadm": {"process_admin"}, "deleg": {"viewer"},
		"fin": {"finance"}, "vendor": nil,
	} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name,
			Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	u := map[string]*user{"admin": login(t, srv.URL, "admin@"+slug+".test", testPassword)}
	for _, n := range []string{"pm", "pmo", "dev", "sponsor", "tester", "ufficio", "portfolio", "procadm", "deleg", "fin", "vendor"} {
		u[n] = login(t, srv.URL, n+"@"+slug+".test", testPassword)
	}
	run := func(fn func(tx pgx.Tx) error) error { return d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn) }
	admin := u["admin"]

	// Ruolo personalizzato con il solo projects.plan (ufficio di PMO): si assegna dall'amministrazione.
	role := admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Ufficio PMO", "permissions": []string{"element.read", "projects.plan"}}, http.StatusCreated)
	admin.do("POST", "/api/v1/admin/roles/"+role["id"].(string)+"/assignments", map[string]any{"member_id": u["ufficio"].member}, http.StatusCreated)
	// Delega sul processo dei progetti (responsabile della configurazione).
	if err := run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into role_assignments (tenant_id, id, role_id, member_id, config_kind, config_key)
			select app_tenant(), gen_random_uuid(), r.id, $1, 'process', 'project_standard' from roles r where r.key = 'config_object_processes'`, u["deleg"].member)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Progetto dell'amministratore; poi PM, PMO e sponsor sono altre persone.
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale fornitori", "template": "contract", "no_phases": true,
		"start": "2027-01-04", "end": "2027-06-30"}, http.StatusCreated)
	pk := pj["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": u["pm"].member, "replace": true}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/pmo", map[string]any{"reason": "prova", "member_id": u["pmo"].member}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/sponsor", map[string]any{"reason": "prova", "member_id": u["sponsor"].member}, http.StatusOK)
	wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Sviluppo portale",
		"delivery_mode": "supplier", "estimate_effort_days": 30, "start": "2027-02-01", "end": "2027-05-31"}, http.StatusCreated)
	wpID := wp["id"].(string)
	admin.do("PUT", "/api/v1/plan-items/"+wpID+"/supplier", map[string]any{"contract_amount_cents": 5000000, "contact_id": u["vendor"].member,
		"supplier_updates": true}, http.StatusOK)

	// --- Chi pianifica -------------------------------------------------------------------
	for name, want := range map[string]bool{
		"pm": true, "pmo": true, "ufficio": true, "portfolio": true, "procadm": true, "deleg": true, "sponsor": true, // sponsor: element.write + un ruolo
		"dev": false, "tester": false, "fin": false,
	} {
		if got := u[name].do("GET", "/api/v1/projects/"+pk+"/plan", nil, http.StatusOK)["can_edit"]; got != want {
			t.Errorf("G20: %s pianifica %s = %v, atteso %v", name, pk, got, want)
		}
	}
	// Chi non c'entra non aggiunge voci, non cambia la scadenza e non sposta le date (prima bastava element.write).
	for _, name := range []string{"dev", "tester"} {
		u[name].do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "milestone", "title": "Abusiva", "date": "2027-03-01"}, http.StatusForbidden)
		u[name].do("PUT", "/api/v1/plan-items/"+wpID+"/supplier", map[string]any{"contract_ref": "X"}, http.StatusForbidden)
	}
	u["procadm"].do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "milestone", "title": "Collaudo", "date": "2027-05-31"}, http.StatusCreated)
	u["sponsor"].do("PUT", "/api/v1/plan-items/"+wpID+"/supplier", map[string]any{"contract_ref": "Ordine 7/2027"}, http.StatusOK)

	// Chi decide sui SAL: PM, PMO, projects.plan (anche per implicazione da portfolio.admin).
	for name, want := range map[string][2]bool{
		"pm": {true, true}, "pmo": {true, true}, "ufficio": {true, true}, "portfolio": {true, true},
		"sponsor": {false, false}, "procadm": {false, false}, "deleg": {false, false}, "fin": {false, true},
	} {
		sv := u[name].do("GET", "/api/v1/plan-items/"+wpID+"/supplier", nil, http.StatusOK)
		if sv["can_decide"] != want[0] || sv["can_revoke"] != want[1] {
			t.Errorf("G20/G24: %s can_decide=%v can_revoke=%v, attesi %v", name, sv["can_decide"], sv["can_revoke"], want)
		}
	}
	vs := u["vendor"].do("POST", "/api/v1/plan-items/"+wpID+"/claims", map[string]any{"percent": 40, "amount_cents": 2000000}, http.StatusCreated)
	claimID := vs["claims"].([]any)[0].(map[string]any)["id"].(string)
	for _, name := range []string{"sponsor", "procadm", "deleg", "dev", "fin"} {
		u[name].do("POST", "/api/v1/progress-claims/"+claimID+"/decision", map[string]any{"outcome": "accepted"}, http.StatusForbidden)
	}
	// Lo sponsor (pianifica) non accetta nemmeno inserendo il SAL con «accetta subito».
	u["sponsor"].do("POST", "/api/v1/plan-items/"+wpID+"/claims", map[string]any{"percent": 50, "accept": true}, http.StatusForbidden)
	// Non si annulla l'accettazione di un SAL non ancora accettato.
	u["pm"].do("POST", "/api/v1/progress-claims/"+claimID+"/revoke", map[string]any{"note": "errore"}, http.StatusUnprocessableEntity)
	sv := u["pm"].do("POST", "/api/v1/progress-claims/"+claimID+"/decision", map[string]any{"outcome": "accepted"}, http.StatusOK)
	if sv["progress"] != 40.0 || sv["accepted_cents"] != 2000000.0 {
		t.Fatalf("SAL accettato dal PM: progress=%v accettati=%v", sv["progress"], sv["accepted_cents"])
	}

	// --- Annullare l'accettazione ----------------------------------------------------------
	u["sponsor"].do("POST", "/api/v1/progress-claims/"+claimID+"/revoke", map[string]any{"note": "importo sbagliato"}, http.StatusForbidden)
	u["pm"].do("POST", "/api/v1/progress-claims/"+claimID+"/revoke", map[string]any{"note": "  "}, http.StatusUnprocessableEntity)
	sv = u["fin"].do("POST", "/api/v1/progress-claims/"+claimID+"/revoke", map[string]any{"note": "Importo sbagliato: era 1.500.000"}, http.StatusOK)
	c0 := sv["claims"].([]any)[0].(map[string]any)
	if c0["status"] != "rejected" || c0["state"] != "Respinto" || c0["revoked_by"] != "fin" || c0["revoke_note"] != "Importo sbagliato: era 1.500.000" || c0["revoked_at"] == nil {
		t.Fatalf("G24: SAL dopo l'annullamento: %v", c0)
	}
	if sv["progress"] != 0.0 || sv["accepted_cents"] != 0.0 {
		t.Fatalf("G24: il SAL annullato conta ancora: progress=%v accettati=%v", sv["progress"], sv["accepted_cents"])
	}
	// Il fornitore ridichiara, anche con una percentuale più bassa di quella annullata.
	vs = u["vendor"].do("POST", "/api/v1/plan-items/"+wpID+"/claims", map[string]any{"percent": 30, "amount_cents": 1500000}, http.StatusCreated)
	if n := len(vs["claims"].([]any)); n != 2 {
		t.Fatalf("G24: nuovo SAL dopo l'annullamento: %d SAL", n)
	}
	// Deliverable: accettato per errore, torna da consegnare e si riconsegna.
	sv = u["pm"].do("POST", "/api/v1/plan-items/"+wpID+"/deliverables", map[string]any{"title": "Manuale d'uso"}, http.StatusCreated)
	delID := sv["deliverables"].([]any)[0].(map[string]any)["id"].(string)
	u["vendor"].do("POST", "/api/v1/deliverables/"+delID+"/deliver", map[string]any{"note": "versione 1"}, http.StatusOK)
	u["pmo"].do("POST", "/api/v1/deliverables/"+delID+"/decision", map[string]any{"outcome": "accepted"}, http.StatusOK)
	u["dev"].do("POST", "/api/v1/deliverables/"+delID+"/revoke", map[string]any{"note": "x"}, http.StatusForbidden)
	sv = u["pm"].do("POST", "/api/v1/deliverables/"+delID+"/revoke", map[string]any{"note": "Manca il capitolo sulla sicurezza"}, http.StatusOK)
	d0 := sv["deliverables"].([]any)[0].(map[string]any)
	if d0["status"] != "rejected" || d0["state"] != "Da consegnare" || d0["revoked_by"] != "pm" {
		t.Fatalf("G24: deliverable dopo l'annullamento: %v", d0)
	}
	u["vendor"].do("POST", "/api/v1/deliverables/"+delID+"/deliver", map[string]any{"note": "versione 2"}, http.StatusOK)
	// Registro e avviso al fornitore.
	var audited, notified int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action in ('plan.claim.revoke', 'plan.deliverable.revoke')`,
		ten.TenantID).Scan(&audited); err != nil {
		t.Fatal(err)
	}
	if err := run(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select count(*) from notifications where member_id = $1 and payload->>'event' in ('claim_revoked', 'deliverable_revoked')`,
			u["vendor"].member).Scan(&notified)
	}); err != nil {
		t.Fatal(err)
	}
	if audited != 2 || notified != 2 {
		t.Fatalf("G24: registro %d (attesi 2), avvisi al fornitore %d (attesi 2)", audited, notified)
	}

	// --- Il PM invita il contatto del fornitore -------------------------------------------
	invite := func(who, email string, status int) map[string]any {
		return u[who].do("POST", "/api/v1/plan-items/"+wpID+"/supplier/contact-invite", map[string]any{"email": email, "display_name": "Giulia Esterna"}, status)
	}
	invite("sponsor", "giulia@fornitore.test", http.StatusForbidden) // pianifica, ma non decide sul fornitore
	invite("pm", "non-una-email", http.StatusUnprocessableEntity)
	out := invite("pm", "giulia@fornitore.test", http.StatusOK)
	if out["invited"] != true || out["emailed"] != false {
		t.Fatalf("G25: esito dell'invito: %v", out)
	}
	cs := out["supplier"].(map[string]any)["contacts"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["name"] != "Giulia Esterna" || cs[0].(map[string]any)["invited"] != true {
		t.Fatalf("G25: contatto invitato: %v", cs)
	}
	var status string
	var roles, adminNotices int
	if err := run(func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select m.status, (select count(*) from role_assignments ra where ra.member_id = m.id and ra.element_id is null)
			from members m where m.email = 'giulia@fornitore.test'`).Scan(&status, &roles); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `select count(*) from notifications where member_id = (select id from members where email = $1)
			and payload->>'event' = 'contact_invited'`, "admin@"+slug+".test").Scan(&adminNotices)
	}); err != nil {
		t.Fatal(err)
	}
	if status != "invited" || roles != 0 || adminNotices != 1 {
		t.Fatalf("G25: membro invitato status=%q ruoli=%d avvisi all'amministratore=%d", status, roles, adminNotices)
	}
	// Una persona che c'è già diventa il contatto senza un invito nuovo.
	out = invite("pm", "dev@"+slug+".test", http.StatusOK)
	if out["invited"] != false || out["supplier"].(map[string]any)["contacts"].([]any)[0].(map[string]any)["id"] != u["dev"].member {
		t.Fatalf("G25: persona già presente: %v", out)
	}

	// --- La scadenza del progetto ----------------------------------------------------------
	admin.do("POST", "/api/v1/projects", map[string]any{"title": "Data sbagliata", "deadline": "31/12/2027"}, http.StatusUnprocessableEntity)
	np := u["dev"].do("POST", "/api/v1/projects", map[string]any{"title": "Adeguamento normativo", "deadline": "2027-03-31", "no_phases": true}, http.StatusCreated)
	nk := np["key"].(string)
	u["dev"].do("POST", "/api/v1/projects/"+nk+"/items", map[string]any{"kind": "work_package", "title": "Analisi", "delivery_mode": "waterfall",
		"start": "2027-03-01", "end": "2027-04-30"}, http.StatusCreated)
	ov := u["dev"].do("GET", "/api/v1/projects/"+nk+"/overview", nil, http.StatusOK)
	head, num := ov["project"].(map[string]any), ov["numbers"].(map[string]any)
	if head["deadline"] != "2027-03-31" || num["target_kind"] != "project" || num["margin_days"] == nil || num["margin_days"].(float64) >= 0 {
		t.Fatalf("G27: scadenza del progetto nato da zero: %v %v margine %v", head["deadline"], num["target_kind"], num["margin_days"])
	}
	if !rettHasString(num["reasons"], "past_target") {
		t.Fatalf("G27: il semaforo non dice che la previsione supera la scadenza: %v", num["reasons"])
	}
	u["sponsor"].do("PUT", "/api/v1/projects/"+nk+"/deadline", map[string]any{"deadline": "2027-06-30"}, http.StatusForbidden)
	u["dev"].do("PUT", "/api/v1/projects/"+nk+"/deadline", map[string]any{"deadline": "giugno"}, http.StatusUnprocessableEntity)
	p := u["dev"].do("PUT", "/api/v1/projects/"+nk+"/deadline", map[string]any{"deadline": "2027-06-30"}, http.StatusOK)
	if p["project"].(map[string]any)["target"] != "2027-06-30" {
		t.Fatalf("G27: scadenza cambiata: %v", p["project"])
	}
	p = u["dev"].do("PUT", "/api/v1/projects/"+nk+"/deadline", map[string]any{"deadline": ""}, http.StatusOK)
	if h := p["project"].(map[string]any); h["deadline"] != nil || h["target"] != nil || h["target_kind"] != "" {
		t.Fatalf("G27: scadenza tolta: %v", h)
	}

	requestedCorrections(&correctionsEnv{t: t, users: u, run: run}, pk)
}

// requestedCorrections: coerenza (la richiesta segue il progetto) e collegamento di una richiesta.
func requestedCorrections(e *correctionsEnv, otherProject string) {
	t, u := e.t, e.users
	admin := u["admin"]
	ctx := context.Background()
	newRequest := func(title, state string) map[string]any {
		r := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)
		if state != "" {
			if err := e.run(func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `update elements e set state_id = o.id from element_types t
					join options o on o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id and o.name = $2
					where e.id = $1 and t.tenant_id = e.tenant_id and t.id = e.type_id`, r["id"], state)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		return r
	}
	reqState := func(id string) string { return state(t, admin, id) }
	codes := func(ref string) []string {
		var out []string
		for _, c := range admin.do("GET", "/api/v1/projects/"+ref+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)["coherence"].([]any) {
			out = append(out, c.(map[string]any)["code"].(string))
		}
		return out
	}

	// La richiesta approvata diventa il progetto (Pianificazione = dopo l'approvazione).
	r1 := newRequest("Firma digitale dei contratti", "Pianificazione")
	budgetApprovato(t, r1["id"].(string))
	prj := admin.do("POST", "/api/v1/demand/requests/"+r1["key"].(string)+"/project", nil, http.StatusOK)["project"].(map[string]any)
	pk := prj["key"].(string)
	wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Integrazione firma",
		"delivery_mode": "waterfall", "start": "2027-01-11", "end": "2027-02-26"}, http.StatusCreated)

	// --- Le richieste da collegare -----------------------------------------------------------
	r2 := newRequest("Archivio dei contratti firmati", "Pianificazione")
	r3 := newRequest("Ancora in bozza", "")
	keys := func(who string) []string {
		var out []string
		for _, c := range u[who].do("GET", "/api/v1/projects/"+pk+"/request-candidates", nil, http.StatusOK)["items"].([]any) {
			out = append(out, c.(map[string]any)["key"].(string))
		}
		return out
	}
	got := keys("admin")
	if !rettContains(got, r2["key"].(string)) || rettContains(got, r3["key"].(string)) || rettContains(got, r1["key"].(string)) {
		t.Fatalf("F4: candidati %v (atteso %s, non %s né %s)", got, r2["key"], r3["key"], r1["key"])
	}
	u["dev"].do("GET", "/api/v1/projects/"+pk+"/request-candidates", nil, http.StatusForbidden)
	if found := admin.do("GET", "/api/v1/projects/"+pk+"/request-candidates?q="+r2["key"].(string), nil, http.StatusOK)["items"].([]any); len(found) != 1 {
		t.Fatalf("F4: ricerca per chiave: %v", found)
	}

	// --- Il work package parte prima del progetto ------------------------------------------
	admin.do("POST", "/api/v1/elements/"+wp["id"].(string)+"/transitions", map[string]any{"to": "In corso"}, http.StatusOK)
	if c := codes(pk); !rettContains(c, "wp_started_project_planning") {
		t.Fatalf("G28: work package in corso con il progetto in pianificazione: %v", c)
	}
	// Il progetto va in esecuzione: la richiesta lo segue (passaggio di sistema).
	admin.do("POST", "/api/v1/elements/"+prj["id"].(string)+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusOK)
	if s := reqState(r1["id"].(string)); s != "In esecuzione" {
		t.Fatalf("G28: la richiesta non ha seguito il progetto in esecuzione: %q", s)
	}
	if c := codes(pk); len(c) != 0 {
		t.Fatalf("G28: dopo l'avvio non deve restare niente: %v", c)
	}
	// Una richiesta collegata dopo resta indietro: la Panoramica lo dice.
	admin.do("POST", "/api/v1/projects/"+pk+"/requests", map[string]any{"request": r2["id"]}, http.StatusOK)
	if got := keys("admin"); rettContains(got, r2["key"].(string)) {
		t.Fatalf("F4: la richiesta collegata è ancora tra i candidati: %v", got)
	}
	if c := codes(pk); !rettContains(c, "request_behind") {
		t.Fatalf("G28: richiesta collegata in Pianificazione con il progetto in esecuzione: %v", c)
	}
	// Il progetto si chiude con il work package ancora aperto: le richieste in esecuzione si chiudono,
	// il work package aperto si segnala.
	admin.do("POST", "/api/v1/elements/"+r2["id"].(string)+"/transitions", map[string]any{"to": "In esecuzione"}, http.StatusOK)
	admin.do("POST", "/api/v1/elements/"+prj["id"].(string)+"/transitions", map[string]any{"to": "In chiusura"}, http.StatusOK)
	admin.do("POST", "/api/v1/elements/"+prj["id"].(string)+"/transitions", map[string]any{"to": "Chiuso"}, http.StatusOK)
	for _, r := range []map[string]any{r1, r2} {
		if s := reqState(r["id"].(string)); s != "Chiusa" {
			t.Fatalf("G28: la richiesta %s non si è chiusa con il progetto: %q", r["key"], s)
		}
	}
	if c := codes(pk); !rettContains(c, "open_wps_project_closed") || rettContains(c, "request_open_project_closed") {
		t.Fatalf("G28: progetto chiuso: %v", c)
	}
	// Un progetto annullato non tocca la richiesta: la Panoramica chiede di decidere.
	r4 := newRequest("Conservazione a norma", "Pianificazione")
	p4 := admin.do("POST", "/api/v1/demand/requests/"+r4["key"].(string)+"/project", nil, http.StatusOK)["project"].(map[string]any)
	admin.do("POST", "/api/v1/elements/"+p4["id"].(string)+"/transitions", map[string]any{"to": "Annullato", "comment": "accorpato"}, http.StatusOK)
	if s := reqState(r4["id"].(string)); s != "Pianificazione" {
		t.Fatalf("G28: il progetto annullato ha spostato la richiesta: %q", s)
	}
	if c := codes(p4["key"].(string)); !rettContains(c, "request_open_project_cancelled") {
		t.Fatalf("G28: progetto annullato con la richiesta aperta: %v", c)
	}
	// Date: nel progetto di prima (dal 4/1 al 30/6/2027) una milestone cade oltre la fine. Senza
	// richieste, nessun segnale sulle richieste.
	if c := codes(otherProject); len(c) != 0 {
		t.Fatalf("G28: progetto in regola: %v", c)
	}
	admin.do("POST", "/api/v1/projects/"+otherProject+"/items", map[string]any{"kind": "milestone", "title": "Collaudo tardivo", "date": "2099-01-15"}, http.StatusCreated)
	if c := codes(otherProject); len(c) != 1 || c[0] != "items_outside_dates" {
		t.Fatalf("G28: voce fuori dalle date del progetto: %v", c)
	}
}

func rettContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func rettHasString(v any, s string) bool {
	l, _ := v.([]any)
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
