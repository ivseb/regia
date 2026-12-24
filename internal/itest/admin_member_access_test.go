//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

func TestMemberEffectiveAccessExplainsScopeAndExpiry(t *testing.T) {
	e := newAdminEnv(t)
	companyID := e.admin.do("POST", "/api/v1/org/units", map[string]any{
		"name": "Società", "kind": "company",
	}, http.StatusCreated)["id"].(string)
	e.admin.do("PATCH", "/api/v1/org/units/"+companyID, map[string]any{
		"member_role_id": e.roleID("contributor"),
	}, http.StatusOK)
	member := e.createMember("collaborator")
	group := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Architetti"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/groups/"+group+"/members", map[string]any{"member_id": member.member}, http.StatusNoContent)
	arch := e.roleID("architect")
	assignment := e.admin.do("POST", "/api/v1/admin/roles/"+arch+"/assignments", map[string]any{
		"group_id": group,
	}, http.StatusCreated)["id"].(string)
	path := "/api/v1/admin/members/" + member.member + "/access"
	out := e.admin.do("GET", path, nil, http.StatusOK)
	var company, byGroup bool
	for _, grant := range eaList(out["grants"]) {
		company = company || (grant["source"] == "membership" && grant["scope"] == "unit" &&
			grant["scope_id"] == companyID && grant["unit_kind"] == "company" &&
			grant["include_sub"] == false && grant["state"] == "active")
		byGroup = byGroup || (grant["source"] == "group" && grant["scope"] == "tenant" &&
			grant["holder_id"] == group && grant["assignment_id"] == assignment && grant["state"] == "active")
	}
	if !company || !byGroup {
		t.Fatalf("mancano gli incarichi della società e del gruppo: %v", out["grants"])
	}
	var companyWrite bool
	for _, perm := range eaList(out["permissions"]) {
		companyWrite = companyWrite || (perm["permission"] == "element.write" && perm["scope_id"] == companyID && perm["include_sub"] == false)
	}
	if !companyWrite {
		t.Fatalf("manca il permesso limitato alla società: %v", out["permissions"])
	}
	d := needDB(t)
	if _, err := d.Owner.Exec(context.Background(), `update group_members set expires_at = now() - interval '1 minute'
		where tenant_id = $1 and group_id = $2 and member_id = $3`, e.ten.TenantID, group, member.member); err != nil {
		t.Fatal(err)
	}
	out = e.admin.do("GET", path, nil, http.StatusOK)
	var expired bool
	for _, grant := range eaList(out["grants"]) {
		expired = expired || (grant["assignment_id"] == assignment && grant["state"] == "expired" && grant["holder_expiry"] != nil)
	}
	if !expired {
		t.Fatalf("manca l'incarico scaduto del gruppo: %v", out["grants"])
	}
	for _, perm := range eaList(out["permissions"]) {
		if perm["permission"] == "architecture.write" && perm["scope"] == "tenant" {
			t.Fatalf("il ruolo scaduto conferisce ancora accesso sull'organizzazione: %v", perm)
		}
	}
}

// La scheda dice gli stessi permessi che il controllo degli accessi applica: gli incarichi su un'unità ci sono, quelli
// scaduti restano leggibili ma non danno più niente.
func TestMemberAccessShowsUnitAndExpiredAssignments(t *testing.T) {
	e := newAdminEnv(t)
	member := e.createMember("collaborator")
	dept := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Salute", "kind": "department"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/org/units/"+dept+"/assignments", map[string]any{"role_id": e.roleID("viewer"), "member_id": member.member, "until": "2030-03-31",
		"reason": "Segue la salute"}, http.StatusCreated)
	expired := e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("editor")+"/assignments", map[string]any{"member_id": member.member},
		http.StatusCreated)["id"].(string)
	if _, err := needDB(t).Owner.Exec(context.Background(), `update role_assignments set valid_from = now() - interval '2 days',
		expires_at = now() - interval '1 day' where id = $1`, expired); err != nil {
		t.Fatal(err)
	}
	out := e.admin.do("GET", "/api/v1/admin/members/"+member.member+"/access", nil, http.StatusOK)
	var onUnit, wasEditor bool
	for _, g := range eaList(out["grants"]) {
		onUnit = onUnit || (g["scope"] == "unit" && g["scope_name"] == "Salute" && g["source"] == "direct" && g["include_sub"] == true && g["state"] == "active" && g["last_day"] == "2030-03-31")
		wasEditor = wasEditor || (g["assignment_id"] == expired && g["state"] == "expired")
	}
	if !onUnit || !wasEditor {
		t.Fatalf("mancano l'incarico sul reparto o quello scaduto: %v", out["grants"])
	}
	for _, p := range eaList(out["permissions"]) {
		if p["scope"] != "unit" || p["permission"] == "element.write" {
			t.Fatalf("un incarico scaduto dà ancora permessi: %v", p)
		}
	}
	person := e.admin.do("GET", "/api/v1/admin/members/"+member.member, nil, http.StatusOK)
	if roles := eaList(person["roles"]); len(roles) != 0 {
		t.Fatalf("il ruolo scaduto compare ancora tra quelli validi: %v", roles)
	}
}

func TestUnitOnlyRoleCannotBeAssignedAcrossOrganization(t *testing.T) {
	e := newAdminEnv(t)
	member := e.createMember("collaborator")
	role := e.roleID("unit_read")
	want := "validation.role.organization_scope"
	if got := errCode(t, e.admin, "POST", "/api/v1/admin/roles/"+role+"/assignments",
		map[string]any{"member_id": member.member}, http.StatusUnprocessableEntity); got != want {
		t.Fatalf("codice dell'assegnazione: %s", got)
	}
	if got := errCode(t, e.admin, "POST", "/api/v1/admin/members",
		map[string]any{"mode": "invite", "email": e.email("other"), "role_ids": []string{role}}, http.StatusUnprocessableEntity); got != want {
		t.Fatalf("codice dell'invito: %s", got)
	}
}
