//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// Da dove arrivano le persone di un gruppo: reparto, gruppo aziendale, file.

func (e *adminEnv) group(name string) map[string]any {
	e.t.Helper()
	for _, it := range e.admin.do("GET", "/api/v1/admin/groups", nil, http.StatusOK)["items"].([]any) {
		if g := it.(map[string]any); g["name"] == name {
			return g
		}
	}
	e.t.Fatalf("gruppo %q non trovato", name)
	return nil
}

func namesOf(v any) string {
	out := []string{}
	for _, it := range v.([]any) {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m["name"].(string))
		} else {
			out = append(out, it.(string))
		}
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

func TestGroupPeopleFromUnit(t *testing.T) {
	e := newAdminEnv(t)
	anna, bruno, carla, dario := e.createMember("anna"), e.createMember("bruno"), e.createMember("carla"), e.createMember("dario")
	unit := func(name, parent string) string {
		in := map[string]any{"name": name, "kind": "department"}
		if parent != "" {
			in["parent_id"] = parent
		}
		return e.admin.do("POST", "/api/v1/org/units", in, http.StatusCreated)["id"].(string)
	}
	sicurezza := unit("Reparto sicurezza", "")
	presidio := unit("Presidio", sicurezza)
	join := func(u string, p *user) {
		e.admin.do("PUT", "/api/v1/org/units/"+u+"/members/"+p.member, map[string]any{"role": "member"}, http.StatusOK)
	}
	join(sicurezza, anna)
	join(presidio, carla)
	const name = "Chi lavora in sicurezza"
	id := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": name}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("editor")+"/assignments", map[string]any{"group_id": id}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/admin/groups/"+id+"/members", map[string]any{"member_id": bruno.member}, http.StatusNoContent)
	people := func(want string) {
		t.Helper()
		if got := namesOf(e.group(name)["members"]); got != want {
			t.Fatalf("persone del gruppo: %q, attese %q", got, want)
		}
	}

	pv := e.admin.do("GET", "/api/v1/admin/groups/"+id+"/unit-preview?unit_id="+sicurezza, nil, http.StatusOK)
	if namesOf(pv["joining"]) != "Anna" || namesOf(pv["leaving"]) != "Bruno" {
		t.Fatalf("anteprima: %v", pv)
	}
	people("Bruno")
	set := func(unit string, sub bool, want int) map[string]any {
		return e.admin.do("PUT", "/api/v1/admin/groups/"+id+"/unit", map[string]any{"unit_id": unit, "include_sub": sub}, want)
	}
	set(sicurezza, false, http.StatusNoContent)
	people("Anna")
	if u := asObj(e.group(name)["unit"]); u["name"] != "Reparto sicurezza" || u["include_sub"] != false {
		t.Fatalf("provenienza: %v", u)
	}

	// Chi entra nel reparto entra nel gruppo, con i suoi permessi; chi esce lo perde.
	join(sicurezza, dario)
	people("Anna,Dario")
	if !strings.Contains(fmt.Sprint(asObj(dario.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["permissions"]), "element.write") {
		t.Fatal("chi entra nel reparto non riceve i permessi del gruppo")
	}
	e.admin.do("DELETE", "/api/v1/org/units/"+sicurezza+"/members/"+dario.member, nil, http.StatusNoContent)
	people("Anna")
	// Anche il responsabile è del reparto.
	e.admin.do("PATCH", "/api/v1/org/units/"+sicurezza, map[string]any{"manager_id": bruno.member}, http.StatusOK)
	people("Anna,Bruno")

	// I reparti sotto valgono solo se lo si chiede, e seguono gli spostamenti.
	set(sicurezza, true, http.StatusNoContent)
	people("Anna,Bruno,Carla")
	e.admin.do("POST", "/api/v1/org/units/"+presidio+"/move", map[string]any{"parent_id": unit("Esercizio", "")}, http.StatusOK)
	people("Anna,Bruno")

	// A mano non si cambia.
	if c := errCode(t, e.admin, "POST", "/api/v1/admin/groups/"+id+"/members", map[string]any{"member_id": dario.member}, http.StatusConflict); c != "group.unit_managed" {
		t.Fatalf("aggiunta a mano: %s", c)
	}
	if c := errCode(t, e.admin, "DELETE", "/api/v1/admin/groups/"+id+"/members/"+anna.member, nil, http.StatusConflict); c != "group.unit_managed" {
		t.Fatalf("tolta a mano: %s", c)
	}

	// Un reparto non decide chi amministra: né ora né aggiungendo il permesso dopo.
	if c := errCode(t, e.admin, "POST", "/api/v1/admin/roles/"+e.roleID("tenant_admin")+"/assignments", map[string]any{"group_id": id}, http.StatusConflict); c != "group.unit_admin" {
		t.Fatalf("ruolo di amministrazione: %s", c)
	}
	custom := e.admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Lettura di prova", "permissions": []string{"element.read"}}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/roles/"+custom+"/assignments", map[string]any{"group_id": id}, http.StatusCreated)
	if c := errCode(t, e.admin, "PATCH", "/api/v1/admin/roles/"+custom, map[string]any{"name": "Lettura di prova", "permissions": []string{"tenant.admin"}}, http.StatusConflict); c != "group.unit_admin" {
		t.Fatalf("permesso aggiunto al ruolo: %s", c)
	}
	admins := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Chi amministra"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("tenant_admin")+"/assignments", map[string]any{"group_id": admins}, http.StatusCreated)
	if c := errCode(t, e.admin, "PUT", "/api/v1/admin/groups/"+admins+"/unit", map[string]any{"unit_id": sicurezza}, http.StatusConflict); c != "group.unit_admin" {
		t.Fatalf("gruppo che amministra: %s", c)
	}

	// Di nuovo a mano: chi c'è resta e il reparto non conta più.
	set("", false, http.StatusNoContent)
	people("Anna,Bruno")
	join(sicurezza, dario)
	people("Anna,Bruno")
	anna.do("PUT", "/api/v1/admin/groups/"+id+"/unit", map[string]any{"unit_id": sicurezza}, http.StatusForbidden)
}

func TestGroupSourceIsOnlyOne(t *testing.T) {
	e := newIdPEnv(t)
	anna := e.createMember("anna")
	unit := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Pagamenti", "kind": "department"}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/org/units/"+unit+"/members/"+anna.member, map[string]any{"role": "member"}, http.StatusOK)
	id := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Chi paga"}, http.StatusCreated)["id"].(string)
	corporate := e.admin.do("POST", "/api/v1/admin/idp/groups", map[string]any{"external_id": "regia-paga"}, http.StatusCreated)["id"].(string)
	link := func() {
		e.admin.do("POST", "/api/v1/admin/idp/mappings", map[string]any{"idp_group_id": corporate, "group_id": id}, http.StatusCreated)
	}
	link()
	c := e.group("Chi paga")["corporate"].([]any)
	if len(c) != 1 || asObj(c[0])["waiting"] != true {
		t.Fatalf("un gruppo aziendale mai arrivato resta in attesa: %v", c)
	}
	e.admin.do("PUT", "/api/v1/admin/groups/"+id+"/unit", map[string]any{"unit_id": unit}, http.StatusNoContent)
	if g := e.group("Chi paga"); len(g["corporate"].([]any)) != 0 || g["idp_managed"] != false || namesOf(g["members"]) != "Anna" {
		t.Fatalf("il reparto prende il posto del gruppo aziendale: %v", g)
	}
	link()
	if g := e.group("Chi paga"); g["unit"] != nil || len(g["corporate"].([]any)) != 1 {
		t.Fatalf("il gruppo aziendale prende il posto del reparto: %v", g)
	}
	// Quando il gruppo arriva davvero, anche vuoto di persone note, non è più in attesa.
	domain := e.slug + ".test"
	e.admin.do("PUT", "/api/v1/admin/idp/settings", map[string]any{"provisioning": true, "allowed_domains": []string{domain}, "groups_claim": "groups"}, http.StatusNoContent)
	e.oidc("paga-1", "paga@"+domain, map[string]any{"groups": []string{"Regia-Paga"}})
	if c := e.group("Chi paga")["corporate"].([]any); asObj(c[0])["waiting"] != false {
		t.Fatalf("il gruppo è arrivato: %v", c)
	}
}

func TestNestedGroupsClaim(t *testing.T) {
	e := newIdPEnv(t)
	domain := e.slug + ".test"
	settings := func(claim, sep string, want int) {
		t.Helper()
		e.admin.do("PUT", "/api/v1/admin/idp/settings", map[string]any{"provisioning": true, "allowed_domains": []string{domain},
			"groups_claim": claim, "groups_separator": sep}, want)
	}
	settings("groups[].name", "", http.StatusNoContent)
	settings("groups[", "", http.StatusUnprocessableEntity)
	settings("groups", "#", http.StatusUnprocessableEntity)
	editori := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Editori"}, http.StatusCreated)["id"].(string)
	corporate := e.admin.do("POST", "/api/v1/admin/idp/groups", map[string]any{"external_id": "regia-editori"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/idp/mappings", map[string]any{"idp_group_id": corporate, "group_id": editori}, http.StatusCreated)
	email := "nuova@" + domain
	enter := func(claims map[string]any) {
		t.Helper()
		if _, loc := e.oidc("nuova-1", email, claims); loc != "/" {
			t.Fatalf("accesso: %s", loc)
		}
	}
	inGroup := func(want bool, why string) {
		t.Helper()
		if got := strings.Contains(groupNames(e.memberByEmail(email)), "Editori"); got != want {
			t.Fatalf("%s: nel gruppo %v", why, got)
		}
	}
	unreadable := func() bool {
		return asObj(e.admin.do("GET", "/api/v1/admin/idp", nil, http.StatusOK)["settings"])["groups_unreadable_at"] != nil
	}
	notices := func() int {
		n := 0
		for _, it := range e.admin.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
			if strings.Contains(fmt.Sprint(it), "groups_unreadable") {
				n++
			}
		}
		return n
	}
	good := map[string]any{"groups": []any{map[string]any{"id": "7", "name": "regia-editori"}}}
	enter(good)
	inGroup(true, "elenco di oggetti")

	// Una forma che non si capisce non è «nessun gruppo»: la persona resta e chi amministra lo sa, una volta sola.
	enter(map[string]any{"groups": []any{map[string]any{"id": "7"}}})
	enter(map[string]any{"groups": []any{"regia-editori"}})
	inGroup(true, "forma non leggibile")
	if !unreadable() || notices() != 1 {
		t.Fatalf("avviso a chi amministra: %v, notifiche %d", unreadable(), notices())
	}
	enter(good)
	if unreadable() {
		t.Fatal("tornati leggibili, l'avviso resta")
	}
	enter(map[string]any{"groups": []any{}})
	inGroup(false, "elenco vuoto")

	settings("realm_access.roles", "", http.StatusNoContent)
	enter(map[string]any{"realm_access": map[string]any{"roles": []string{"regia-editori"}}})
	inGroup(true, "campo dentro un altro")
	settings("gruppi", ";", http.StatusNoContent)
	enter(map[string]any{"gruppi": "altro"})
	inGroup(false, "testo senza il gruppo")
	enter(map[string]any{"gruppi": "altro;regia-editori"})
	inGroup(true, "testo con separatore")
}

func TestCorporateSignInTrial(t *testing.T) {
	e := newIdPEnv(t)
	c := browser()
	c.Jar = e.admin.c.Jar
	trial := func(claims map[string]any, tweak func(*url.URL)) map[string]any {
		t.Helper()
		e.idp.next(claims)
		cb := getLoc(t, c, getLoc(t, c, e.base+"/api/v1/auth/oidc/test", http.StatusFound), http.StatusFound)
		u, err := url.Parse(cb)
		if err != nil {
			t.Fatal(err)
		}
		if tweak != nil {
			tweak(u)
		}
		if loc := getLoc(t, c, u.String(), http.StatusSeeOther); loc != "/settings/access?tab=identity" {
			t.Fatalf("ritorno dalla prova: %s", loc)
		}
		return asObj(e.admin.do("GET", "/api/v1/admin/idp/test", nil, http.StatusOK)["test"])
	}
	if e.admin.do("GET", "/api/v1/admin/idp/test", nil, http.StatusOK)["test"] != nil {
		t.Fatal("nessuna prova fatta")
	}
	who := map[string]any{"sub": "altra-persona", "email": "altra@esterno.test", "email_verified": true, "department": "Segreto",
		"realm_access": map[string]any{"roles": []string{"regia-pmo", "regia-dpo"}}}
	got := trial(who, nil)
	if got["problem"] != "" || got["status"] != "absent" || got["account"] != "altra@esterno.test" {
		t.Fatalf("prova con il campo sbagliato: %v", got)
	}
	fields := got["candidates"].([]any)
	if len(fields) != 1 || asObj(fields[0])["path"] != "realm_access.roles" || namesOf(asObj(fields[0])["values"]) != "regia-dpo,regia-pmo" || strings.Contains(fmt.Sprint(got), "Segreto") {
		t.Fatalf("campi proposti: %v", got)
	}
	// La sessione è ancora quella di chi amministra, e la persona provata non è stata creata.
	if me := e.admin.do("GET", "/api/v1/me", nil, http.StatusOK); !strings.HasPrefix(fmt.Sprint(me["email"]), "admin@") {
		t.Fatalf("la prova ha cambiato la sessione: %v", me)
	}
	if e.memberByEmail("altra@esterno.test") != nil {
		t.Fatal("la prova ha creato una persona")
	}
	e.admin.do("PUT", "/api/v1/admin/idp/settings", map[string]any{"groups_claim": "realm_access.roles"}, http.StatusNoContent)
	if got = trial(who, nil); got["status"] != "read" || namesOf(got["groups"]) != "regia-dpo,regia-pmo" {
		t.Fatalf("prova con il campo giusto: %v", got)
	}
	got = trial(who, func(u *url.URL) { u.RawQuery = "error=access_denied&state=" + u.Query().Get("state") })
	if got["problem"] != "denied" {
		t.Fatalf("prova annullata: %v", got)
	}
	e.createMember("anna").do("GET", "/api/v1/auth/oidc/test", nil, http.StatusForbidden)
}

func TestGroupImport(t *testing.T) {
	e := newAdminEnv(t)
	anna, bruno := e.createMember("anna"), e.createMember("bruno")
	unit := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Infrastruttura", "code": "INF", "kind": "department"}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/org/units/"+unit+"/members/"+anna.member, map[string]any{"role": "member"}, http.StatusOK)
	old := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Infrastrutture"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("auditor")+"/assignments", map[string]any{"group_id": old}, http.StatusCreated)
	e.admin.do("POST", "/api/v1/admin/groups/"+old+"/members", map[string]any{"member_id": bruno.member}, http.StatusNoContent)
	count := func() int {
		return len(e.admin.do("GET", "/api/v1/admin/groups", nil, http.StatusOK)["items"].([]any))
	}
	before := count()
	send := func(step, csv, sha string, want int) map[string]any {
		t.Helper()
		return e.admin.do("POST", "/api/v1/admin/groups/import/"+step, map[string]any{"csv": csv, "sha256": sha}, want)
	}
	file := "\ufeffgruppo;ruoli;gruppo aziendale;reparto\r\nTester;Lettore, tester;regia-tester;\r\ninfrastrutture;EDITOR|Auditor;;inf\r\n;;;\r\n"
	pv := send("preview", file, "", http.StatusOK)
	rows := pv["rows"].([]any)
	if pv["create"] != 1.0 || pv["update"] != 1.0 || pv["errors"] != 0.0 || len(rows) != 2 || count() != before {
		t.Fatalf("anteprima: %v", pv)
	}
	if r := asObj(rows[1]); namesOf(r["roles"]) != "Editor" || r["unit"] != "inf" || r["leaving"] != 1.0 || r["line"] != 3.0 {
		t.Fatalf("riga del gruppo che c'è già: %v", r)
	}
	if c := errCode(t, e.admin, "POST", "/api/v1/admin/groups/import/confirm", map[string]any{"csv": file, "sha256": "x"}, http.StatusUnprocessableEntity); c != "validation.groups.csv_changed" {
		t.Fatalf("file cambiato: %s", c)
	}
	if done := send("confirm", file, pv["sha256"].(string), http.StatusOK); done["applied"] != true {
		t.Fatalf("conferma: %v", done)
	}
	if g := e.group("Tester"); namesOf(g["roles"]) != "Lettore,Tester" || asObj(g["corporate"].([]any)[0])["name"] != "regia-tester" {
		t.Fatalf("gruppo nuovo: %v", g)
	}
	if g := e.group("Infrastrutture"); namesOf(g["roles"]) != "Auditor,Editor" || namesOf(g["members"]) != "Anna" {
		t.Fatalf("gruppo che c'era già: %v", g)
	}
	// La seconda volta non cambia nulla.
	if again := send("preview", file, "", http.StatusOK); again["unchanged"] != 2.0 {
		t.Fatalf("seconda volta: %v", again)
	}

	bad := "gruppo;ruoli;gruppo aziendale;reparto\nNuovo;Astronauta;;\n;Editor;;\nDue;;a;INF\nTre;;;Luna\nQuattro;Editor;;\nCinque;tenant_admin;;INF\n"
	pv = send("preview", bad, "", http.StatusOK)
	want := []string{"validation.groups.role_unknown", "validation.groups.name_missing", "validation.groups.two_sources", "validation.groups.unit_unknown", "", "group.unit_admin"}
	for i, it := range pv["rows"].([]any) {
		code := ""
		if x := asObj(it)["error"]; x != nil {
			code = asObj(x)["code"].(string)
		}
		if code != want[i] {
			t.Errorf("riga %d: %q, atteso %q", i+2, code, want[i])
		}
	}
	n := count()
	send("confirm", bad, pv["sha256"].(string), http.StatusUnprocessableEntity)
	if count() != n {
		t.Fatal("un file con errori ha creato dei gruppi")
	}
	anna.do("POST", "/api/v1/admin/groups/import/preview", map[string]any{"csv": file}, http.StatusForbidden)
}

func TestSuggestedGroupRoles(t *testing.T) {
	e := newAdminEnv(t)
	id := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Risk management"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Amici"}, http.StatusCreated)
	if g := e.group("Risk management"); namesOf(g["suggested_roles"]) != "Lettore,Risk manager" || len(g["roles"].([]any)) != 0 {
		t.Fatalf("ruoli proposti, non dati: %v", g)
	}
	e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("viewer")+"/assignments", map[string]any{"group_id": id}, http.StatusCreated)
	if g := e.group("Risk management"); namesOf(g["suggested_roles"]) != "Risk manager" {
		t.Fatalf("un ruolo già dato non si propone: %v", g)
	}
	if g := e.group("Amici"); len(g["suggested_roles"].([]any)) != 0 {
		t.Fatalf("nome sconosciuto, nessuna proposta: %v", g)
	}
}
