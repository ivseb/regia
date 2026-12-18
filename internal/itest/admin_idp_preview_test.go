//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"testing"
)

func TestIdPPreviewGroupChanges(t *testing.T) {
	e := newAdminEnv(t)
	user := e.createMember("simulato")
	path := "/api/v1/admin/idp/preview"
	group := func(name, key string) string {
		id := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": name}, http.StatusCreated)["id"].(string)
		e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID(key)+"/assignments", map[string]any{"group_id": id}, http.StatusCreated)
		return id
	}
	a, b := group("Economia", "finance"), group("Pubblicazione", "release_manager")
	e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("viewer")+"/assignments", map[string]any{"member_id": user.member}, http.StatusCreated)
	user.do("POST", path, map[string]any{"member_id": user.member}, http.StatusForbidden)
	other := newAdminEnv(t)
	other.admin.do("POST", path, map[string]any{"member_id": user.member}, http.StatusNotFound)
	simulate := func(from, to string, finance, release bool) {
		t.Helper()
		res := e.admin.do("POST", path, map[string]string{"member_id": user.member, "from": from, "to": to}, http.StatusOK)
		after := cObj(res["after"])
		perms := cList(after["permissions"])
		if !slices.Contains(perms, any("element.read")) || slices.Contains(perms, any("finance.write")) != finance || slices.Contains(perms, any("release.manage")) != release {
			t.Fatalf("anteprima errata: %v", res)
		}
		if n := len(cList(e.admin.do("GET", "/api/v1/admin/idp", nil, http.StatusOK)["groups"])); n != 0 {
			t.Fatal("mappature temporanee conservate")
		}
	}
	simulate("", "local:"+a, true, false)
	e.admin.do("POST", "/api/v1/admin/groups/"+a+"/members", map[string]any{"member_id": user.member}, http.StatusNoContent)
	simulate("local:"+a, "local:"+b, false, true)
	simulate("local:"+a, "", false, false)
	// Allineamento di una mappatura già presente. L'appartenenza reale resta invariata.
	src := e.admin.do("POST", "/api/v1/admin/idp/groups", map[string]any{"external_id": "gruppo-rilasci", "display_name": "Rilasci IdP"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/idp/mappings", map[string]any{"idp_group_id": src, "group_id": b}, http.StatusCreated)
	projected := e.admin.do("POST", path, map[string]string{"member_id": user.member, "to": "idp:" + src}, http.StatusOK)
	if !slices.Contains(cList(cObj(projected["after"])["permissions"]), any("release.manage")) {
		t.Fatalf("mappatura esistente ignorata: %v", projected)
	}
	e.admin.do("POST", path, map[string]string{"member_id": user.member, "to": "local:" + b}, http.StatusNotFound)
	e.admin.do("POST", path, map[string]string{"member_id": user.member, "from": "idp:" + src}, http.StatusNotFound)
	now := cList(cObj(user.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["permissions"])
	if !slices.Contains(now, any("finance.write")) || slices.Contains(now, any("release.manage")) {
		t.Fatalf("diritti reali alterati: %v", now)
	}
}
