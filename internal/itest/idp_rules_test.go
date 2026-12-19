//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

const scimEnterprise = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"

// rulesEnv è un'organizzazione con SCIM attivo, per provare reparto e regole dell'IdP.
type rulesEnv struct {
	*idpEnv
	scim *scimClient
}

func newRulesEnv(t *testing.T) *rulesEnv {
	e := newIdPEnv(t)
	tok := e.admin.do("POST", "/api/v1/admin/idp/scim-tokens", map[string]any{"name": "Entra ID"}, http.StatusCreated)["token"].(string)
	return &rulesEnv{idpEnv: e, scim: &scimClient{t: t, base: e.base, token: tok}}
}

func (e *rulesEnv) unit(name, code string) string {
	e.t.Helper()
	return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department", "code": code}, http.StatusCreated)["id"].(string)
}

func (e *rulesEnv) role(name string) string {
	e.t.Helper()
	return e.admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": name, "permissions": []string{"element.read"}}, http.StatusCreated)["id"].(string)
}

// scimUser crea un utente con il reparto nell'estensione enterprise.
func (e *rulesEnv) scimUser(name, department string) string {
	e.t.Helper()
	email := name + "@" + e.slug + ".test"
	body := map[string]any{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:User"}, "userName": email, "active": true,
		"displayName": name, "emails": []any{map[string]any{"value": email, "primary": true}}}
	if department != "" {
		body["schemas"] = []string{"urn:ietf:params:scim:schemas:core:2.0:User", scimEnterprise}
		body[scimEnterprise] = map[string]any{"department": department}
	}
	return e.scim.do("POST", "/Users", body, http.StatusCreated)["id"].(string)
}

func (e *rulesEnv) setDepartment(id, department string) {
	e.t.Helper()
	e.scim.do("PATCH", "/Users/"+id, patchOp(map[string]any{"op": "replace", "path": scimEnterprise + ":department", "value": department}), http.StatusOK)
}

func (e *rulesEnv) idpGroup(name string, members ...string) string {
	e.t.Helper()
	refs := []any{}
	for _, m := range members {
		refs = append(refs, map[string]any{"value": m})
	}
	return e.scim.do("POST", "/Groups", map[string]any{"displayName": name, "externalId": "grp-" + name, "members": refs}, http.StatusCreated)["id"].(string)
}

func (e *rulesEnv) removeFromGroup(group, member string) {
	e.t.Helper()
	e.scim.do("PATCH", "/Groups/"+group, patchOp(map[string]any{"op": "Remove", "path": `members[value eq "` + member + `"]`}), http.StatusOK)
}

func (e *rulesEnv) addToGroup(group, member string) {
	e.t.Helper()
	e.scim.do("PATCH", "/Groups/"+group, patchOp(map[string]any{"op": "add", "path": "members", "value": []any{map[string]any{"value": member}}}), http.StatusOK)
}

func (e *rulesEnv) rule(group, role, scope string, confirm bool, want int) map[string]any {
	e.t.Helper()
	return e.admin.do("POST", "/api/v1/admin/idp/rules", map[string]any{"idp_group_id": group, "role_id": role, "scope": scope, "confirm_org": confirm}, want)
}

// primaryOf dà l'unità principale della persona ("" se non c'è).
func (e *rulesEnv) primaryOf(member string) string {
	e.t.Helper()
	var id *string
	if err := testDB.Owner.QueryRow(context.Background(), `select (select unit_id::text from unit_members where tenant_id = $1 and member_id = $2 and is_primary)`,
		e.ten.TenantID, member).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	if id == nil {
		return ""
	}
	return *id
}

// active conta gli incarichi non revocati di una persona con quel ruolo; unit vuota = organizzazione, "*" = qualsiasi.
func (e *rulesEnv) active(member, role, origin, unit string) int {
	e.t.Helper()
	var n int
	err := testDB.Owner.QueryRow(context.Background(), `select count(*) from role_assignments where tenant_id = $1 and member_id = $2
		and role_id = $3 and origin = $4 and revoked_at is null and (expires_at is null or expires_at > now())
		and ($5 = '*' or coalesce(unit_id::text, '') = $5)`, e.ten.TenantID, member, role, origin, unit).Scan(&n)
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *rulesEnv) assignmentID(member, role, unit string) string {
	e.t.Helper()
	var id string
	if err := testDB.Owner.QueryRow(context.Background(), `select id::text from role_assignments where tenant_id = $1 and member_id = $2 and role_id = $3
		and unit_id = $4 and revoked_at is null`, e.ten.TenantID, member, role, unit).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *rulesEnv) intField(m map[string]any, k string) int { return int(m[k].(float64)) }

// S28: una regola vale per tutti i reparti, l'unità si legge dalla persona; l'anteprima conta; l'ambito
// organizzazione chiede conferma; gli esterni non ricevono ruoli d'organizzazione; l'uscita dal gruppo toglie
// solo l'incarico di quella regola.
func TestIdPRulePrimaryUnit(t *testing.T) {
	e := newRulesEnv(t)
	claims := e.unit("Reparto sinistri", "SIN")
	pm, observer := e.role("PM"), e.role("Osservatore")
	ana, bruno := e.scimUser("ana", "sin"), e.scimUser("bruno", "")
	if got := e.primaryOf(ana); got != claims {
		t.Fatalf("unità principale di ana: %q, attesa %q", got, claims)
	}
	if got := e.primaryOf(bruno); got != "" {
		t.Fatalf("bruno non ha reparto ma ha l'unità %q", got)
	}
	external, err := tenant.AddMember(context.Background(), testDB, tenant.MemberInput{TenantSlug: e.slug, Email: "esterno@" + e.slug + ".test",
		Name: "esterno", Password: testPassword, MemberType: "supplier"})
	if err != nil {
		t.Fatal(err)
	}
	pmGroup := e.idpGroup("PM", ana, bruno)
	obsGroup := e.idpGroup("Osservatori", ana, bruno, external)

	// Anteprima: 1 persona su 1 unità, 1 senza unità principale.
	pv := e.admin.do("POST", "/api/v1/admin/idp/rules/preview", map[string]any{"idp_group_id": pmGroup, "role_id": pm, "scope": "primary_unit"}, http.StatusOK)
	if e.intField(pv, "people") != 1 || e.intField(pv, "units") != 1 || e.intField(pv, "without_unit") != 1 {
		t.Fatalf("anteprima della regola sull'unità: %v", pv)
	}
	pv = e.admin.do("POST", "/api/v1/admin/idp/rules/preview", map[string]any{"idp_group_id": obsGroup, "role_id": observer, "scope": "org"}, http.StatusOK)
	if e.intField(pv, "people") != 2 || e.intField(pv, "externals") != 1 || pv["needs_confirm"] != true {
		t.Fatalf("anteprima della regola sull'organizzazione: %v", pv)
	}

	e.rule(pmGroup, pm, "primary_unit", false, http.StatusCreated)
	if e.active(ana, pm, "idp_rule", claims) != 1 || e.active(bruno, pm, "idp_rule", "*") != 0 {
		t.Fatal("la regola sull'unità principale non ha dato l'incarico ad ana (e solo a lei)")
	}

	// L'ambito organizzazione chiede una conferma esplicita.
	if c := errCode(t, e.admin, "POST", "/api/v1/admin/idp/rules", map[string]any{"idp_group_id": obsGroup, "role_id": observer, "scope": "org"}, http.StatusUnprocessableEntity); c != "validation.idp_rule.confirm_org" {
		t.Fatalf("codice senza conferma: %q", c)
	}
	e.rule(obsGroup, observer, "org", true, http.StatusCreated)
	if e.active(ana, observer, "idp_rule", "") != 1 || e.active(bruno, observer, "idp_rule", "") != 1 {
		t.Fatal("la regola d'organizzazione non ha dato l'incarico a chi è nel gruppo")
	}
	if n := e.active(external, observer, "idp_rule", "*"); n != 0 {
		t.Fatalf("l'esterno ha ricevuto %d incarichi d'organizzazione", n)
	}

	// Gli incarichi da regola non si revocano a mano, e la scheda non offre il pulsante.
	id := e.assignmentID(ana, pm, claims)
	if c := errCode(t, e.admin, "POST", "/api/v1/assignments/"+id+"/revoke", map[string]any{"reason": "prova"}, http.StatusUnprocessableEntity); c != "validation.assignment.idp_rule" {
		t.Fatalf("codice della revoca a mano: %q", c)
	}
	for _, it := range e.admin.do("GET", "/api/v1/org/units/"+claims+"/assignments", nil, http.StatusOK)["items"].([]any) {
		if x := it.(map[string]any); x["id"] == id && (x["can_revoke"] != false || x["origin"] != "idp_rule") {
			t.Fatalf("scheda dell'unità: %v", x)
		}
	}

	// Uscita dal gruppo PM: cade l'incarico di quella regola e solo quello.
	e.removeFromGroup(pmGroup, ana)
	if e.active(ana, pm, "idp_rule", "*") != 0 {
		t.Fatal("l'incarico PM è rimasto dopo l'uscita dal gruppo")
	}
	if e.active(ana, observer, "idp_rule", "") != 1 {
		t.Fatal("è caduto anche l'incarico di un'altra regola")
	}
	e.addToGroup(pmGroup, ana)
	if e.active(ana, pm, "idp_rule", claims) != 1 {
		t.Fatal("rientrata nel gruppo, l'incarico non è tornato")
	}
	// Tolta la regola, cade l'incarico che dava.
	rules := e.admin.do("GET", "/api/v1/admin/idp/rules", nil, http.StatusOK)["items"].([]any)
	for _, it := range rules {
		if r := it.(map[string]any); r["role_id"] == pm {
			e.admin.do("DELETE", "/api/v1/admin/idp/rules/"+r["id"].(string), nil, http.StatusNoContent)
		}
	}
	if e.active(ana, pm, "idp_rule", "*") != 0 || e.active(ana, observer, "idp_rule", "") != 1 {
		t.Fatal("cancellare la regola doveva togliere solo i suoi incarichi")
	}
}

// S29: chi cambia reparto porta con sé gli incarichi da regola; quelli manuali legati alla vecchia unità
// aspettano la conferma dei responsabili e decadono se nessuno li conferma entro la data.
func TestIdPMoveConfirms(t *testing.T) {
	e := newRulesEnv(t)
	ctx := context.Background()
	payments, claims := e.unit("Reparto pagamenti", "PAG"), e.unit("Reparto sinistri", "SIN")
	mgrP, mgrS, other := e.createMember("capopag"), e.createMember("capo-sin"), e.createMember("altro")
	e.admin.do("PATCH", "/api/v1/org/units/"+payments, map[string]any{"manager_id": mgrP.member}, http.StatusOK)
	e.admin.do("PATCH", "/api/v1/org/units/"+claims, map[string]any{"manager_id": mgrS.member}, http.StatusOK)

	pm, ref, rev, obs := e.role("PM"), e.role("Referente"), e.role("Revisore"), e.role("Osservatore")
	luca := e.scimUser("luca", "PAG")
	group := e.idpGroup("PM", luca)
	e.rule(group, pm, "primary_unit", false, http.StatusCreated)
	if e.active(luca, pm, "idp_rule", payments) != 1 {
		t.Fatal("luca non ha il PM su Pagamenti")
	}
	manual := map[string]string{}
	for name, role := range map[string]string{"a": ref, "b": rev, "c": obs} {
		e.admin.do("POST", "/api/v1/org/units/"+payments+"/assignments", map[string]any{"role_id": role, "member_id": luca, "reason": "Aiuto " + name}, http.StatusCreated)
		manual[name] = e.assignmentID(luca, role, payments)
	}

	e.setDepartment(luca, "SIN")
	if e.primaryOf(luca) != claims {
		t.Fatal("luca non è passato a Sinistri")
	}
	if e.active(luca, pm, "idp_rule", claims) != 1 || e.active(luca, pm, "idp_rule", payments) != 0 {
		t.Fatal("l'incarico da regola non ha seguito la persona")
	}
	for k, id := range manual {
		var pending bool
		if err := testDB.Owner.QueryRow(ctx, `select confirm_by = current_date + 30 from role_assignments where id = $1`, id).Scan(&pending); err != nil || !pending {
			t.Fatalf("incarico manuale %s senza scadenza di conferma (%v)", k, err)
		}
	}
	for _, m := range []*user{mgrP, mgrS} {
		var n int
		if err := testDB.Owner.QueryRow(ctx, `select count(*) from notifications where member_id = $1 and kind = 'access' and payload->>'event' = 'assignment_confirm'`, m.member).Scan(&n); err != nil || n != 1 {
			t.Fatalf("avvisi di conferma per il responsabile: %d (%v)", n, err)
		}
	}

	// Chi non guida né amministra non conferma; il responsabile della vecchia unità sì, anche quello della nuova.
	other.do("POST", "/api/v1/assignments/"+manual["a"]+"/confirm", nil, http.StatusForbidden)
	for _, it := range mgrP.do("GET", "/api/v1/org/units/"+payments+"/assignments", nil, http.StatusOK)["items"].([]any) {
		if x := it.(map[string]any); x["id"] == manual["a"] && (x["can_confirm"] != true || x["confirm_by"] == nil) {
			t.Fatalf("scheda dell'unità per il responsabile: %v", x)
		}
	}
	mgrP.do("POST", "/api/v1/assignments/"+manual["a"]+"/confirm", nil, http.StatusNoContent)
	mgrS.do("POST", "/api/v1/assignments/"+manual["c"]+"/confirm", nil, http.StatusNoContent)
	mgrP.do("POST", "/api/v1/assignments/"+manual["a"]+"/confirm", nil, http.StatusNotFound)

	// L'incarico non confermato decade al giro periodico dopo la data.
	if _, err := e.srv.Access().RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if e.active(luca, rev, "manual", payments) != 1 {
		t.Fatal("l'incarico è decaduto prima della data")
	}
	if _, err := testDB.Owner.Exec(ctx, `update role_assignments set confirm_by = current_date - 1 where id = $1`, manual["b"]); err != nil {
		t.Fatal(err)
	}
	if _, err := e.srv.Access().RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if e.active(luca, rev, "manual", payments) != 0 {
		t.Fatal("l'incarico non confermato è rimasto su Pagamenti")
	}
	if e.active(luca, ref, "manual", payments) != 1 || e.active(luca, obs, "manual", payments) != 1 {
		t.Fatal("gli incarichi confermati sono decaduti")
	}
	var reason string
	if err := testDB.Owner.QueryRow(ctx, `select revoke_reason from role_assignments where id = $1`, manual["b"]).Scan(&reason); err != nil || reason != "not_confirmed" {
		t.Fatalf("motivo della decadenza: %q (%v)", reason, err)
	}
}

// S34: un reparto che non corrisponde a nessuna unità va in coda, senza incarichi da regola; «Colloca» salva
// l'alias, colloca le persone e dà gli incarichi.
func TestIdPUnplacedQueue(t *testing.T) {
	e := newRulesEnv(t)
	liq := e.unit("Liquidazioni", "")
	pm := e.role("PM")
	paola, piero := e.scimUser("paola", "SIN-LIQ"), e.scimUser("piero", "sin-liq")
	byName := e.scimUser("nome", "liquidazioni")
	group := e.idpGroup("PM", paola, piero, byName)
	e.rule(group, pm, "primary_unit", false, http.StatusCreated)

	if e.primaryOf(byName) != liq || e.active(byName, pm, "idp_rule", liq) != 1 {
		t.Fatal("il reparto uguale al nome dell'unità non è stato abbinato")
	}
	queue := e.admin.do("GET", "/api/v1/admin/idp/unplaced", nil, http.StatusOK)["items"].([]any)
	if len(queue) != 1 || queue[0].(map[string]any)["count"].(float64) != 2 || !strings.EqualFold(queue[0].(map[string]any)["value"].(string), "sin-liq") {
		t.Fatalf("coda da collocare: %v", queue)
	}
	if e.primaryOf(paola) != "" || e.active(paola, pm, "idp_rule", "*") != 0 {
		t.Fatal("chi è in coda ha ricevuto un'unità o un incarico da regola")
	}

	e.admin.do("POST", "/api/v1/admin/idp/unplaced/locate", map[string]any{"value": "SIN-LIQ", "unit_id": liq}, http.StatusOK)
	for _, m := range []string{paola, piero} {
		if e.primaryOf(m) != liq || e.active(m, pm, "idp_rule", liq) != 1 {
			t.Fatalf("dopo «Colloca» la persona %s non ha unità o incarico", m)
		}
	}
	var alias bool
	if err := testDB.Owner.QueryRow(context.Background(), `select 'sin-liq' = any(array(select lower(a) from unnest(idp_aliases) a)) from org_units where id = $1`, liq).Scan(&alias); err != nil || !alias {
		t.Fatalf("alias non salvato (%v)", err)
	}
	if left := e.admin.do("GET", "/api/v1/admin/idp/unplaced", nil, http.StatusOK)["items"].([]any); len(left) != 0 {
		t.Fatalf("la coda non si è svuotata: %v", left)
	}
	// Un reparto già abbinato non si può collocare di nuovo.
	e.admin.do("POST", "/api/v1/admin/idp/unplaced/locate", map[string]any{"value": "SIN-LIQ", "unit_id": liq}, http.StatusUnprocessableEntity)
}

// Senza SCIM il reparto arriva dal claim OIDC configurato.
func TestIdPDepartmentClaim(t *testing.T) {
	e := newIdPEnv(t)
	liq := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Liquidazioni", "kind": "department", "code": "LIQ"}, http.StatusCreated)["id"].(string)
	domain := e.slug + ".test"
	e.admin.do("PUT", "/api/v1/admin/idp/settings", map[string]any{"provisioning": true, "allowed_domains": []string{domain},
		"groups_claim": "groups", "department_claim": "reparto"}, http.StatusNoContent)
	e.oidc("sub-dora", "dora@"+domain, map[string]any{"groups": []string{}, "reparto": "liq"})
	m := e.memberByEmail("dora@" + domain)
	if m == nil {
		t.Fatal("membro non creato")
	}
	var primary string
	if err := testDB.Owner.QueryRow(context.Background(), `select coalesce((select unit_id::text from unit_members where member_id = $1 and is_primary), '')`, m["id"]).Scan(&primary); err != nil || primary != liq {
		t.Fatalf("unità principale dal claim: %q (%v)", primary, err)
	}
}
