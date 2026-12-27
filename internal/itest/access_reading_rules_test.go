//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// orgRole dà alla persona un ruolo sull'organizzazione.
func orgRole(t *testing.T, e *tracEnv, u *user, key string) *user {
	t.Helper()
	e.admin.do("POST", "/api/v1/admin/roles/"+spRole(t, e, key)+"/assignments", map[string]any{"member_id": u.member}, http.StatusCreated)
	return u
}

// companyOf crea la società, dove chi arriva dopo entra da solo.
func companyOf(t *testing.T, e *tracEnv) string {
	t.Helper()
	var id string
	if err := testDB.Owner.QueryRow(context.Background(), `insert into org_units (tenant_id, name, kind, member_role_id) values ($1, 'Assicurazioni', 'company', $2) returning id::text`,
		e.tenantID, spRole(t, e, "company_member")).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func notices(t *testing.T, member, element string) int {
	t.Helper()
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from notifications where member_id = $1 and element_id = $2`, member, element).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func elementID(t *testing.T, u *user, ref string) string {
	t.Helper()
	return u.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)["element"].(map[string]any)["id"].(string)
}

// Una story con l'accesso ristretto non compare nella board di chi non è fra chi la vede, e non gli si affida.
func TestConfidentialStoryOnBoard(t *testing.T) {
	e := newTracEnv(t)
	space, key := teamStory(t, e, "Core", spUnit(t, e, "Reparto pagamenti", "department", "", ""), "Accordo segreto")
	id := elementID(t, e.admin, key)
	reader := orgRole(t, e, unitMember(t, e, "lettore"), "viewer")
	board := func() string { return reader.doRaw("GET", "/api/v1/work/spaces/"+space+"/board", nil).body }
	if !strings.Contains(board(), key) {
		t.Fatal("la story aperta non è nella board")
	}
	e.admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)
	reader.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	if b := board(); strings.Contains(b, key) || strings.Contains(b, "Accordo segreto") {
		t.Fatalf("la board mostra una story riservata: %s", b)
	}
	if b := e.admin.doRaw("GET", "/api/v1/work/spaces/"+space+"/board", nil).body; !strings.Contains(b, key) {
		t.Fatalf("chi la vede non la trova più nella board: %s", b)
	}
	e.admin.do("PUT", "/api/v1/work/elements/"+key+"/assignee", map[string]any{"member_id": reader.member}, http.StatusUnprocessableEntity)
	e.admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true, "members": []string{reader.member}}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/work/elements/"+key+"/assignee", map[string]any{"member_id": reader.member}, http.StatusOK)
}

// Il reparto che ha chiesto una richiesta la legge anche se ne risponde un altro; non la modifica, e se diventa
// riservata non la vede più.
func TestRequestingUnitReads(t *testing.T) {
	e := newTracEnv(t)
	head := unitMember(t, e, "capo")
	claims, tech := spUnit(t, e, "Reparto sinistri", "department", "", head.member), spUnit(t, e, "Reparto tecnologia", "department", "", "")
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Denuncia dal telefono", "sponsor_id": e.admin.member, "requesting_unit_id": claims}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+req+"/unit", map[string]any{"unit_id": tech, "reason": "La realizza la tecnologia"}, http.StatusNoContent)

	el := head.do("GET", "/api/v1/elements/"+req, nil, http.StatusOK)["element"].(map[string]any)
	head.do("PATCH", "/api/v1/elements/"+req, map[string]any{"version": el["version"], "title": "Cambiata"}, http.StatusForbidden)
	if found := head.doRaw("GET", "/api/v1/elements?q=telefono", nil).body; !strings.Contains(found, "Denuncia dal telefono") {
		t.Fatalf("la richiesta non è nell'elenco di chi l'ha chiesta: %s", found)
	}
	if s := e.admin.do("GET", "/api/v1/elements/"+req+"/sharing", nil, http.StatusOK); s["requesting"] != "Reparto sinistri" || len(s["inherited"].([]any)) != 0 {
		t.Fatalf("condivisioni della richiesta: %v", s)
	}

	e.admin.do("PUT", "/api/v1/elements/"+req+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)
	head.do("GET", "/api/v1/elements/"+req, nil, http.StatusNotFound)
	e.admin.do("PUT", "/api/v1/elements/"+req+"/confidential", map[string]any{"on": false, "members": []string{}}, http.StatusOK)
	head.do("GET", "/api/v1/elements/"+req, nil, http.StatusOK)
	e.admin.do("PATCH", "/api/v1/demand/requests/"+req, map[string]any{"requesting_unit_id": tech}, http.StatusNoContent)
	head.do("GET", "/api/v1/elements/"+req, nil, http.StatusNotFound)
}

// Chi legge attraverso il proprio reparto riceve gli avvisi e può seguire; chi non apre l'elemento no.
func TestNoticesReachUnitReaders(t *testing.T) {
	e := newTracEnv(t)
	head, stranger := unitMember(t, e, "capo"), unitMember(t, e, "estranea")
	_, key := teamStory(t, e, "Liquidazioni", spUnit(t, e, "Reparto sinistri", "department", "", head.member), "Perizia online")
	id := elementID(t, e.admin, key)
	e.admin.do("POST", "/api/v1/elements/"+id+"/watchers", map[string]any{"member_id": head.member}, http.StatusOK)
	e.admin.do("POST", "/api/v1/elements/"+id+"/watchers", map[string]any{"member_id": stranger.member}, http.StatusUnprocessableEntity)
	e.admin.do("POST", "/api/v1/elements/"+id+"/comments", map[string]any{"body": "@capo @estranea guardate la perizia"}, http.StatusCreated)
	if n := notices(t, head.member, id); n == 0 {
		t.Fatal("il responsabile del reparto non ha ricevuto l'avviso")
	}
	if n := notices(t, stranger.member, id); n != 0 {
		t.Fatalf("chi non apre la story ha ricevuto %d avvisi", n)
	}
}

// Il revisore legge ciò che è della società e non lo modifica, anche se l'appartenenza alla società darebbe la modifica.
func TestAuditorDoesNotWrite(t *testing.T) {
	e := newTracEnv(t)
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta della società", "sponsor_id": e.admin.member}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+req+"/unit", map[string]any{"unit_id": companyOf(t, e), "reason": "È di tutti"}, http.StatusNoContent)
	auditor := orgRole(t, e, unitMember(t, e, "revisore"), "auditor")
	el := auditor.do("GET", "/api/v1/elements/"+req, nil, http.StatusOK)["element"].(map[string]any)
	auditor.do("PATCH", "/api/v1/elements/"+req, map[string]any{"version": el["version"], "title": "Ritocco"}, http.StatusForbidden)
	auditor.do("POST", "/api/v1/elements/"+req+"/comments", map[string]any{"body": "Una nota"}, http.StatusForbidden)
	auditor.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta del revisore"}, http.StatusForbidden)
	e.admin.do("PUT", "/api/v1/work/elements/"+req+"/assignee", map[string]any{"member_id": auditor.member}, http.StatusOK)
	auditor.do("PATCH", "/api/v1/elements/"+req, map[string]any{"version": el["version"], "title": "Ritocco"}, http.StatusForbidden)
	// Con un ruolo che modifica torna a modificare: il divieto è di chi fa solo il revisore.
	orgRole(t, e, auditor, "editor")
	el = auditor.do("GET", "/api/v1/elements/"+req, nil, http.StatusOK)["element"].(map[string]any)
	auditor.do("PATCH", "/api/v1/elements/"+req, map[string]any{"version": el["version"], "title": "Ritocco del revisore"}, http.StatusOK)
}

// Chi appartiene solo alla società legge e commenta ciò che è della società e apre richieste; modifica quelle che ha
// aperto finché non partono, e ciò che gli è affidato. La scheda lo dice elemento per elemento.
func TestCompanyMemberReadsAndOpensRequests(t *testing.T) {
	e := newTracEnv(t)
	company := companyOf(t, e)
	person, other := orgRole(t, e, unitMember(t, e, "impiegata"), "viewer"), unitMember(t, e, "collega")
	units := person.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"].(map[string]any)["request_units"].([]any)
	if len(units) != 1 || units[0].(map[string]any)["id"] != company {
		t.Fatalf("la persona non può aprire richieste nella società: %v", units)
	}
	edit := func(u *user, id, title string, want int) {
		t.Helper()
		d := u.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)
		if d["can_write"] != (want == http.StatusOK) {
			t.Fatalf("la scheda dice can_write %v, il server risponde %d", d["can_write"], want)
		}
		u.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": d["element"].(map[string]any)["version"], "title": title}, want)
	}
	theirs := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta di tutti", "unit_id": company}, http.StatusCreated)["id"].(string)
	edit(person, theirs, "Ritocco", http.StatusForbidden)
	person.do("PATCH", "/api/v1/demand/requests/"+theirs, map[string]any{"driver": "efficiency"}, http.StatusForbidden)
	person.do("POST", "/api/v1/elements/"+theirs+"/comments", map[string]any{"body": "Una nota"}, http.StatusCreated)

	mine := person.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo badge", "unit_id": company}, http.StatusCreated)["id"].(string)
	edit(person, mine, "Nuovo badge aziendale", http.StatusOK)
	person.do("PATCH", "/api/v1/demand/requests/"+mine, map[string]any{"driver": "efficiency"}, http.StatusNoContent)
	edit(other, mine, "Ritocco", http.StatusForbidden)

	e.admin.do("PUT", "/api/v1/work/elements/"+theirs+"/assignee", map[string]any{"member_id": person.member}, http.StatusOK)
	edit(person, theirs, "Richiesta affidata", http.StatusOK)
	person.do("PATCH", "/api/v1/demand/requests/"+theirs, map[string]any{"driver": "efficiency"}, http.StatusNoContent)
	e.admin.do("PUT", "/api/v1/work/elements/"+theirs+"/assignee", map[string]any{"member_id": ""}, http.StatusOK)
	edit(person, theirs, "Ancora", http.StatusForbidden)
}

// Il motivo di un'assenza lo legge chi la può registrare; agli altri restano le date.
func TestAbsenceReasonIsPrivate(t *testing.T) {
	e := newTracEnv(t)
	person, reader := unitMember(t, e, "assente"), orgRole(t, e, unitMember(t, e, "lettore"), "viewer")
	orgRole(t, e, person, "editor")
	person.do("POST", "/api/v1/work/absences", map[string]any{"from": "2027-03-01", "to": "2027-03-05", "kind": "sick", "note": "visita medica"}, http.StatusCreated)
	const path = "/api/v1/work/absences?from=2027-03-01&to=2027-03-31"
	first := func(u *user) map[string]any {
		return u.do("GET", path, nil, http.StatusOK)["items"].([]any)[0].(map[string]any)
	}
	if a := first(person); a["kind"] != "sick" || a["note"] != "visita medica" {
		t.Fatalf("la persona non rilegge la sua assenza: %v", a)
	}
	if a := first(reader); a["kind"] != "" || a["note"] != nil || a["from"] != "2027-03-01" {
		t.Fatalf("un collega legge il motivo dell'assenza: %v", a)
	}
}

// Nella richiesta di un altro nessuno nomina sé stesso sponsor, né da solo né attraverso un proprio gruppo.
func TestSponsorIsNotSelfAppointed(t *testing.T) {
	e := newTracEnv(t)
	editor, other := orgRole(t, e, unitMember(t, e, "editor"), "editor"), unitMember(t, e, "direttrice")
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale"}, http.StatusCreated)["id"].(string)
	group := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Sponsor di area"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/groups/"+group+"/members", map[string]any{"member_id": editor.member}, http.StatusNoContent)
	path := "/api/v1/elements/" + req + "/stakeholders/sponsor"
	editor.do("PUT", path, map[string]any{"member_id": editor.member}, http.StatusUnprocessableEntity)
	editor.do("PUT", path, map[string]any{"group_id": group}, http.StatusUnprocessableEntity)
	editor.do("PUT", path, map[string]any{"member_id": other.member}, http.StatusOK)
}

// Un responsabile non prende un permesso che non ha dandolo a un gruppo di cui fa parte.
func TestManagerGainsNothingThroughGroup(t *testing.T) {
	e := newTracEnv(t)
	head := unitMember(t, e, "capo")
	claims := spUnit(t, e, "Reparto sinistri", "department", "", head.member)
	group := func(name string, people ...string) string {
		id := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": name}, http.StatusCreated)["id"].(string)
		for _, m := range people {
			e.admin.do("POST", "/api/v1/admin/groups/"+id+"/members", map[string]any{"member_id": m}, http.StatusNoContent)
		}
		return id
	}
	assign := func(role string, holder map[string]any, want int) {
		t.Helper()
		body := map[string]any{"role_id": spRole(t, e, role), "reason": "Serve al reparto"}
		for k, v := range holder {
			body[k] = v
		}
		head.do("POST", "/api/v1/org/units/"+claims+"/assignments", body, want)
	}
	assign("editor", map[string]any{"group_id": group("Periti")}, http.StatusCreated)
	assign("editor", map[string]any{"group_id": group("Capi", head.member)}, http.StatusUnprocessableEntity)
	assign("editor", map[string]any{"holder_unit_id": claims}, http.StatusUnprocessableEntity)
	assign("viewer", map[string]any{"holder_unit_id": claims}, http.StatusCreated) // non dà niente che non abbia già
}

// Chi ha solo l'incarico di gestire gli iter o gli organi li apre e li cambia, senza bisogno di un altro ruolo.
func TestConfigManagersWorkAlone(t *testing.T) {
	e := newTracEnv(t)
	approvals, bodies, nobody := unitMember(t, e, "iter"), unitMember(t, e, "organi"), unitMember(t, e, "nessuno")
	e.admin.do("POST", "/api/v1/config-owners", map[string]any{"area": "approvals", "member_id": approvals.member}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/config-owners", map[string]any{"area": "governance", "member_id": bodies.member}, http.StatusCreated)
	nobody.do("GET", "/api/v1/approval-policies", nil, http.StatusForbidden)
	items := approvals.do("GET", "/api/v1/approval-policies", nil, http.StatusOK)["items"].([]any)
	if len(items) == 0 {
		t.Fatal("nessun iter")
	}
	approvals.do("GET", "/api/v1/approval-policies/"+items[0].(map[string]any)["id"].(string), nil, http.StatusOK)
	body := e.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": "Comitato", "kind": "steering", "chair_id": e.admin.member}, http.StatusCreated)["id"].(string)
	nobody.do("PATCH", "/api/v1/governance/bodies/"+body, map[string]any{"name": "Abusivo"}, http.StatusForbidden)
	bodies.do("PATCH", "/api/v1/governance/bodies/"+body, map[string]any{"name": "Comitato investimenti"}, http.StatusOK)
}

// Un controllo si apre con la lettura della conformità da ogni strada: non basta leggere gli elementi. Chi gestisce i
// rischi legge i controlli che li mitigano, non il resto della conformità.
func TestControlsNeedComplianceRead(t *testing.T) {
	e := newU5Env(t, map[string]tenant.MemberInput{
		"co": {Roles: []string{"compliance_officer"}}, "rm": {Roles: []string{"risk_manager"}}, "lettore": {Roles: []string{"viewer"}},
	})
	key := u5Str(e.users["co"].do("POST", "/api/v1/grc/controls", map[string]any{"title": "Doppia firma dei pagamenti"}, http.StatusCreated), "key")
	e.users["rm"].do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	e.users["rm"].do("GET", "/api/v1/grc/controls", nil, http.StatusForbidden)
	e.users["lettore"].do("GET", "/api/v1/elements/"+key, nil, http.StatusForbidden)
	if body := e.users["lettore"].doRaw("GET", "/api/v1/elements?q=doppia", nil).body; strings.Contains(body, key) {
		t.Fatalf("la ricerca mostra un controllo a un lettore: %s", body)
	}
	if body := e.users["rm"].doRaw("GET", "/api/v1/elements?q=doppia", nil).body; !strings.Contains(body, key) {
		t.Fatalf("la ricerca non mostra il controllo a chi gestisce i rischi: %s", body)
	}
}
