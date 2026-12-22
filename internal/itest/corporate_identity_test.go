//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Identità aziendale (migrazioni 0102-0103): scalata chiusa, esterni a zero ruoli,
// OIDC con creazione al primo accesso e gruppi mappati, SCIM 2.0.

// Un ruolo con tenant.admin è un amministratore pieno, come quello di sistema: dà anche i ruoli più forti e
// agisce sugli altri amministratori. La delega limitata passa dai responsabili delle unità
// (TestUnitManagerAssignsDelegableRoles). Un invito senza ruoli resta senza ruoli.
func TestTenantAdminRoleIsFullAdmin(t *testing.T) {
	e := newAdminEnv(t)
	adminRole := e.roleID("tenant_admin")
	delegato := e.admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Amministrazione delegata",
		"permissions": []string{"tenant.admin", "element.read"}}, http.StatusCreated)["id"].(string)
	d := e.createMember("delegato")
	if m := e.memberDetail(d.member); len(m["roles"].([]any)) != 0 {
		t.Fatalf("un membro senza ruoli scelti non deve averne: %v", m["roles"])
	}
	e.admin.do("POST", "/api/v1/admin/roles/"+delegato+"/assignments", map[string]any{"member_id": d.member}, http.StatusCreated)

	res := d.do("POST", "/api/v1/admin/members", map[string]any{"email": e.email("esterno"), "mode": "invite"}, http.StatusCreated)
	if m := e.memberDetail(res["member_id"].(string)); len(m["roles"].([]any)) != 0 || m["only_viewer"] != false {
		t.Fatalf("esterno invitato: %v", m["roles"])
	}
	altro := e.createMember("altro")
	d.do("POST", "/api/v1/admin/roles/"+adminRole+"/assignments", map[string]any{"member_id": altro.member}, http.StatusCreated)
	d.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Revisore", "permissions": []string{"audit.read"}}, http.StatusCreated)
	d.do("POST", "/api/v1/admin/members/"+e.admin.member+"/password-link", nil, http.StatusOK)
	d.do("POST", "/api/v1/admin/members/"+altro.member+"/suspend", nil, http.StatusNoContent)
	if m := e.memberDetail(altro.member); m["suspended_source"] != "admin" {
		t.Fatalf("sospensione dall'interfaccia: %v", m["suspended_source"])
	}
}

// ---------------------------------------------------------------------
// OIDC: creazione al primo accesso e gruppi mappati
// ---------------------------------------------------------------------

func groupNames(m map[string]any) string {
	var out []string
	for _, g := range m["groups"].([]any) {
		out = append(out, g.(map[string]any)["name"].(string))
	}
	return strings.Join(out, ",")
}

func TestCorporateIdentityOIDC(t *testing.T) {
	e := newIdPEnv(t)
	domain := e.slug + ".test"
	editori := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Editori " + e.slug}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("editor")+"/assignments", map[string]any{"group_id": editori}, http.StatusCreated)

	// Creazione spenta (default): chi non ha un account non entra.
	if _, loc := e.oidc("nuova-1", "nuova@"+domain, nil); loc != "/?sso_error=unknown_account" {
		t.Fatalf("creazione spenta: %s", loc)
	}
	e.admin.do("PUT", "/api/v1/admin/idp/settings", map[string]any{"provisioning": true, "allowed_domains": []string{"@" + strings.ToUpper(domain)},
		"groups_claim": "ruoli_regia"}, http.StatusNoContent)
	e.admin.do("PUT", "/api/v1/admin/idp/settings", map[string]any{"provisioning": true, "groups_claim": "nome con spazi"}, http.StatusUnprocessableEntity)
	ov := e.admin.do("GET", "/api/v1/admin/idp", nil, http.StatusOK)
	if s := ov["settings"].(map[string]any); fmt.Sprint(s["allowed_domains"]) != "["+domain+"]" || s["groups_claim"] != "ruoli_regia" || !strings.HasSuffix(ov["scim_base_url"].(string), "/scim/v2") {
		t.Fatalf("impostazioni: %v", ov)
	}

	// Primo accesso con dominio ammesso: account e membro nuovi, nessun ruolo.
	u, loc := e.oidc("nuova-1", "nuova@"+domain, map[string]any{"ruoli_regia": []string{"Regia-Editori", "Altro-Gruppo"}})
	if loc != "/" {
		t.Fatalf("primo accesso: %s", loc)
	}
	me := u.do("GET", "/api/v1/me", nil, http.StatusOK)
	if me["active_tenant"] == nil {
		t.Fatalf("il membro nuovo non ha l'organizzazione attiva: %v", me)
	}
	m := e.memberByEmail("nuova@" + domain)
	if m == nil || m["origin"] != "oidc" || len(m["roles"].([]any)) != 0 || m["display_name"] != "Persona nuova-1" {
		t.Fatalf("membro creato: %v", m)
	}

	// I gruppi visti nel claim compaiono da mappare; un gruppo non mappato non dà nulla.
	var regiaEditori string
	for _, it := range e.admin.do("GET", "/api/v1/admin/idp", nil, http.StatusOK)["groups"].([]any) {
		g := it.(map[string]any)
		if g["external_id"] == "Regia-Editori" && g["source"] == "oidc" {
			regiaEditori = g["id"].(string)
		}
	}
	if regiaEditori == "" {
		t.Fatal("il gruppo del claim non compare tra quelli visti dall'IdP")
	}
	if strings.Contains(groupNames(m), "Editori") {
		t.Fatalf("gruppo non mappato ha dato un'appartenenza: %s", groupNames(m))
	}
	mp := e.admin.do("POST", "/api/v1/admin/idp/mappings", map[string]any{"idp_group_id": regiaEditori, "group_id": editori}, http.StatusCreated)["id"].(string)
	// La mappatura vale subito per chi è già nel gruppo dell'IdP.
	if m = e.memberByEmail("nuova@" + domain); !strings.Contains(groupNames(m), "Editori "+e.slug) {
		t.Fatalf("dopo la mappatura: %s", groupNames(m))
	}
	// Il gruppo è governato dall'IdP: a mano non si cambia.
	if c := errCode(t, e.admin, "DELETE", "/api/v1/admin/groups/"+editori+"/members/"+m["id"].(string), nil, http.StatusConflict); c != "group.idp_managed" {
		t.Fatalf("gruppo governato: %s", c)
	}
	altra := e.createMember("interna")
	errCode(t, e.admin, "POST", "/api/v1/admin/groups/"+editori+"/members", map[string]any{"member_id": altra.member}, http.StatusConflict)
	for _, it := range e.admin.do("GET", "/api/v1/admin/groups", nil, http.StatusOK)["items"].([]any) {
		if g := it.(map[string]any); g["id"] == editori && g["idp_managed"] != true {
			t.Fatalf("il gruppo mappato non è segnato come governato: %v", g)
		}
	}

	// Claim assente: nessuna modifica. Claim presente senza il gruppo: si esce.
	e.oidc("nuova-1", "nuova@"+domain, nil)
	if m = e.memberByEmail("nuova@" + domain); !strings.Contains(groupNames(m), "Editori") {
		t.Fatalf("claim assente ha tolto i gruppi: %s", groupNames(m))
	}
	e.oidc("nuova-1", "nuova@"+domain, map[string]any{"_claim_names": map[string]any{"ruoli_regia": "src1"}})
	if m = e.memberByEmail("nuova@" + domain); !strings.Contains(groupNames(m), "Editori") {
		t.Fatalf("overage ha tolto i gruppi: %s", groupNames(m))
	}
	e.oidc("nuova-1", "nuova@"+domain, map[string]any{"ruoli_regia": []string{}})
	if m = e.memberByEmail("nuova@" + domain); strings.Contains(groupNames(m), "Editori") {
		t.Fatalf("claim senza il gruppo: %s", groupNames(m))
	}
	e.oidc("nuova-1", "nuova@"+domain, map[string]any{"ruoli_regia": "regia-editori"}) // stringa singola, maiuscole diverse
	if m = e.memberByEmail("nuova@" + domain); !strings.Contains(groupNames(m), "Editori") {
		t.Fatalf("claim come stringa: %s", groupNames(m))
	}

	// Un altro dominio entra solo con un gruppo mappato; senza, no.
	if _, loc := e.oidc("fuori-1", "fornitore@altrove-"+domain, map[string]any{"ruoli_regia": []string{"Altro-Gruppo"}}); loc != "/?sso_error=unknown_account" {
		t.Fatalf("dominio non ammesso senza gruppi mappati: %s", loc)
	}
	if _, loc := e.oidc("fuori-2", "consulente@altrove-"+domain, map[string]any{"ruoli_regia": []string{"Regia-Editori"}}); loc != "/" {
		t.Fatalf("dominio non ammesso con gruppo mappato: %s", loc)
	}
	// Email non verificata: mai creazione.
	if _, loc := e.oidc("nv-1", "nonverificata@"+domain, map[string]any{"email_verified": false}); loc != "/?sso_error=email_unverified" {
		t.Fatalf("email non verificata: %s", loc)
	}

	// Sospeso: niente organizzazione attiva al login, e la creazione non lo riattiva.
	mid := e.memberByEmail("nuova@" + domain)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/members/"+mid+"/suspend", nil, http.StatusNoContent)
	u, _ = e.oidc("nuova-1", "nuova@"+domain, map[string]any{"ruoli_regia": []string{"Regia-Editori"}})
	if me := u.do("GET", "/api/v1/me", nil, http.StatusOK); me["active_tenant"] != nil {
		t.Fatalf("membro sospeso con organizzazione attiva: %v", me["active_tenant"])
	}
	e.admin.do("POST", "/api/v1/admin/members/"+mid+"/reactivate", nil, http.StatusNoContent)

	// Togliendo l'ultima mappatura il gruppo torna manuale.
	e.admin.do("DELETE", "/api/v1/admin/idp/mappings/"+mp, nil, http.StatusNoContent)
	e.admin.do("POST", "/api/v1/admin/groups/"+editori+"/members", map[string]any{"member_id": altra.member}, http.StatusNoContent)
}

// ---------------------------------------------------------------------
// SCIM 2.0
// ---------------------------------------------------------------------

func TestCorporateIdentitySCIM(t *testing.T) {
	e := newIdPEnv(t)
	domain := e.slug + ".test"
	tok := e.admin.do("POST", "/api/v1/admin/idp/scim-tokens", map[string]any{"name": "Entra ID"}, http.StatusCreated)
	c := &scimClient{t: t, base: e.base, token: tok["token"].(string)}
	if !strings.HasPrefix(c.token, "scim_") {
		t.Fatalf("token: %v", tok)
	}
	(&scimClient{t: t, base: e.base, token: "scim_sbagliato"}).do("GET", "/Users", nil, http.StatusUnauthorized)
	(&scimClient{t: t, base: e.base, token: ""}).do("GET", "/Users", nil, http.StatusUnauthorized)
	if cfg := c.do("GET", "/ServiceProviderConfig", nil, http.StatusOK); cfg["patch"].(map[string]any)["supported"] != true {
		t.Fatalf("configurazione: %v", cfg)
	}

	// Creazione: membro senza ruoli; il filtro lo ritrova (Entra cerca prima di creare).
	email := "mario.rossi@" + domain
	if l := c.do("GET", "/Users?filter="+url.QueryEscape(`userName eq "`+email+`"`), nil, http.StatusOK); l["totalResults"].(float64) != 0 {
		t.Fatalf("prima della creazione: %v", l)
	}
	user := c.do("POST", "/Users", map[string]any{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:User"},
		"userName": email, "externalId": "obj-111", "active": true, "displayName": "Mario Rossi",
		"emails": []any{map[string]any{"value": email, "type": "work", "primary": true}}}, http.StatusCreated)
	uid := user["id"].(string)
	c.do("POST", "/Users", map[string]any{"userName": email}, http.StatusConflict)
	if l := c.do("GET", "/Users?filter="+url.QueryEscape(`userName eq "`+strings.ToUpper(email)+`"`), nil, http.StatusOK); l["totalResults"].(float64) != 1 {
		t.Fatalf("filtro userName: %v", l)
	}
	if l := c.do("GET", "/Users?filter="+url.QueryEscape(`externalId eq "obj-111"`), nil, http.StatusOK); l["totalResults"].(float64) != 1 {
		t.Fatalf("filtro externalId: %v", l)
	}
	c.do("GET", "/Users?filter="+url.QueryEscape(`userName co "mario"`), nil, http.StatusBadRequest)
	m := e.memberDetail(uid)
	if m["origin"] != "scim" || len(m["roles"].([]any)) != 0 || m["status"] != "active" {
		t.Fatalf("membro da SCIM: %v", m)
	}

	// Gruppi: un gruppo mappato in anticipo a mano si adotta alla creazione da SCIM.
	editori := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Editori " + e.slug}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("editor")+"/assignments", map[string]any{"group_id": editori}, http.StatusCreated)
	pre := e.admin.do("POST", "/api/v1/admin/idp/groups", map[string]any{"external_id": "grp-ed", "display_name": "Editori IdP"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/idp/mappings", map[string]any{"idp_group_id": pre, "group_id": editori}, http.StatusCreated)
	grp := c.do("POST", "/Groups", map[string]any{"displayName": "Editori Regia", "externalId": "grp-ed",
		"members": []any{map[string]any{"value": uid}}}, http.StatusCreated)
	if grp["id"] != pre {
		t.Fatalf("il gruppo scritto a mano non è stato adottato: %v", grp)
	}
	if m = e.memberDetail(uid); !strings.Contains(groupNames(m), "Editori "+e.slug) || !strings.Contains(fmt.Sprint(m["roles"]), "editor") {
		t.Fatalf("appartenenza da SCIM: %s %v", groupNames(m), m["roles"])
	}
	// Patch alla Entra ID: rimozione con filtro nel percorso.
	c.do("PATCH", "/Groups/"+pre, patchOp(map[string]any{"op": "Remove", "path": `members[value eq "` + uid + `"]`}), http.StatusOK)
	if m = e.memberDetail(uid); strings.Contains(groupNames(m), "Editori") {
		t.Fatalf("rimozione dal gruppo: %s", groupNames(m))
	}
	c.do("PATCH", "/Groups/"+pre, patchOp(map[string]any{"op": "add", "path": "members", "value": []any{map[string]any{"value": uid}}}), http.StatusOK)
	if l := c.do("GET", "/Groups?excludedAttributes=members&filter=displayName+eq+%22Editori+Regia%22", nil, http.StatusOK); l["totalResults"].(float64) != 1 {
		t.Fatalf("filtro dei gruppi: %v", l)
	}

	// Con SCIM attivo il claim dei gruppi al login non conta.
	e.admin.do("PUT", "/api/v1/admin/idp/settings", map[string]any{"provisioning": false, "groups_claim": "groups"}, http.StatusNoContent)
	e.oidc("sub-mario", email, map[string]any{"groups": []string{}})
	if m = e.memberDetail(uid); !strings.Contains(groupNames(m), "Editori") {
		t.Fatalf("con SCIM il claim ha tolto i gruppi: %s", groupNames(m))
	}

	// Disattivazione alla Entra ID ("False" come stringa): sospeso dall'IdP, sessioni chiuse.
	u, _ := e.oidc("sub-mario", email, nil)
	u.do("GET", "/api/v1/me", nil, http.StatusOK)
	out := c.do("PATCH", "/Users/"+uid, patchOp(map[string]any{"op": "Replace", "path": "active", "value": "False"}), http.StatusOK)
	if out["active"] != false {
		t.Fatalf("dopo la disattivazione: %v", out)
	}
	if m = e.memberDetail(uid); m["status"] != "suspended" || m["suspended_source"] != "idp" {
		t.Fatalf("sospensione dall'IdP: %v %v", m["status"], m["suspended_source"])
	}
	u.do("GET", "/api/v1/me", nil, http.StatusUnauthorized)
	// Riattivazione alla Okta (valore oggetto senza path).
	c.do("PATCH", "/Users/"+uid, patchOp(map[string]any{"op": "replace", "value": map[string]any{"active": true}}), http.StatusOK)
	if m = e.memberDetail(uid); m["status"] != "active" || m["suspended_source"] != nil {
		t.Fatalf("riattivazione dall'IdP: %v", m)
	}
	// Chi sospende un amministratore resta l'unico a poterlo riattivare.
	e.admin.do("POST", "/api/v1/admin/members/"+uid+"/suspend", nil, http.StatusNoContent)
	c.do("PATCH", "/Users/"+uid, patchOp(map[string]any{"op": "replace", "path": "active", "value": true}), http.StatusOK)
	if m = e.memberDetail(uid); m["status"] != "suspended" || m["suspended_source"] != "admin" {
		t.Fatalf("SCIM non deve riattivare una sospensione dell'amministratore: %v %v", m["status"], m["suspended_source"])
	}
	e.admin.do("POST", "/api/v1/admin/members/"+uid+"/reactivate", nil, http.StatusNoContent)

	// DELETE sospende, non cancella.
	c.do("DELETE", "/Users/"+uid, nil, http.StatusNoContent)
	if m = e.memberDetail(uid); m["status"] != "suspended" {
		t.Fatalf("DELETE: %v", m["status"])
	}
	// L'ultimo amministratore non lo sospende nemmeno l'IdP.
	if l := c.do("GET", "/Users?filter="+url.QueryEscape(`userName eq "admin@`+domain+`"`), nil, http.StatusOK); l["totalResults"].(float64) != 1 {
		t.Fatalf("amministratore: %v", l)
	} else {
		aid := l["Resources"].([]any)[0].(map[string]any)["id"].(string)
		c.do("PATCH", "/Users/"+aid, patchOp(map[string]any{"op": "replace", "path": "active", "value": false}), http.StatusConflict)
	}

	// Token di un'altra organizzazione: non vede questi utenti.
	other := newIdPEnv(t)
	oc := &scimClient{t: t, base: other.base, token: other.admin.do("POST", "/api/v1/admin/idp/scim-tokens", map[string]any{"name": "x"}, http.StatusCreated)["token"].(string)}
	oc.do("GET", "/Users/"+uid, nil, http.StatusNotFound)
	if l := oc.do("GET", "/Users?filter="+url.QueryEscape(`userName eq "`+email+`"`), nil, http.StatusOK); l["totalResults"].(float64) != 0 {
		t.Fatalf("isolamento: %v", l)
	}
	// Revoca.
	for _, it := range e.admin.do("GET", "/api/v1/admin/idp", nil, http.StatusOK)["scim_tokens"].([]any) {
		e.admin.do("DELETE", "/api/v1/admin/idp/scim-tokens/"+it.(map[string]any)["id"].(string), nil, http.StatusNoContent)
	}
	c.do("GET", "/Users", nil, http.StatusUnauthorized)
}
