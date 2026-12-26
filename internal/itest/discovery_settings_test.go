//go:build devtools

package itest

import (
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// discoveryCreators cambia chi può creare una Discovery; holders sono coppie tipo e identificativo.
func discoveryCreators(a *user, mode string, status int, holders ...string) map[string]any {
	creators := []map[string]string{}
	for i := 0; i < len(holders); i += 2 {
		creators = append(creators, map[string]string{"kind": holders[i], "id": holders[i+1]})
	}
	return a.do("PUT", "/api/v1/discovery/settings", map[string]any{"creator_mode": mode, "creators": creators, "repositories": []string{}}, status)
}

func TestDiscoveryCreators(t *testing.T) {
	e := newSGEnv(t, "dcreate")
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	group := a.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Analisti"}, 201)["id"].(string)
	unit := a.do("POST", "/api/v1/org/units", map[string]any{"name": "Sinistri", "kind": "department"}, 201)["id"].(string)
	editor := e.member("anna", tenant.MemberInput{Roles: []string{"editor"}})
	viewer := e.member("luca", tenant.MemberInput{Roles: []string{"viewer"}})
	viaGroup := e.member("gina", tenant.MemberInput{Roles: []string{"viewer"}, Groups: []string{"Analisti"}})
	viaUnit := e.member("ugo", tenant.MemberInput{Roles: []string{"viewer"}})
	if _, err := testDB.Owner.Exec(t.Context(), `insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)`, e.tenantID, unit, viaUnit.member); err != nil {
		t.Fatal(err)
	}
	const settings = "/api/v1/discovery/settings"
	a.do("GET", settings, nil, 404)
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true}}, 200)
	// check dice se la persona vede Discovery nel menu, se la pagina le offre di crearne una e se ci riesce.
	check := func(u *user, can bool) {
		t.Helper()
		status := 403
		if can {
			status = 200
		}
		if got := u.do("GET", "/api/v1/me", nil, 200)["active_tenant"].(map[string]any)["discovery"] == true; got != can {
			t.Errorf("%s: menu %v, atteso %v", u.member, got, can)
		}
		if got := u.do("GET", "/api/v1/discovery", nil, 200)["create"]; got != can {
			t.Errorf("%s: crea %v, atteso %v", u.member, got, can)
		}
		u.do("POST", "/api/v1/discovery", map[string]any{"tenant": e.tenantID, "action": "create", "title": "Idea", "text": "Capire"}, status)
	}
	// Appena accesa non c'è niente da configurare: crea chi può aprire una richiesta.
	if got := a.do("GET", settings, nil, 200); got["creator_mode"] != "requests" || len(got["creators"].([]any)) != 0 {
		t.Fatal(got)
	}
	check(viewer, false)
	check(viaGroup, false)
	check(editor, true)
	editor.do("GET", settings, nil, 403)
	discoveryCreators(editor, "chosen", 403)
	discoveryCreators(a, "altro", 422)
	discoveryCreators(a, "chosen", 422, "group", viewer.member)
	if got := a.do("GET", settings, nil, 200); got["creator_mode"] != "requests" {
		t.Fatal("una scelta rifiutata ha cambiato le impostazioni", got)
	}
	got := discoveryCreators(a, "chosen", 200, "group", group, "unit", unit)
	if raw := a.raw(settings, 200); len(got["creators"].([]any)) != 2 || !strings.Contains(raw, "Analisti") || !strings.Contains(raw, "Sinistri") {
		t.Fatal(raw)
	}
	check(viaGroup, true)
	check(viaUnit, true)
	check(viewer, false)
	// Chi ha già una Discovery la ritrova, ma non ne crea altre.
	editor.do("POST", "/api/v1/discovery", map[string]any{"tenant": e.tenantID, "action": "create", "title": "Altra", "text": "Capire"}, 403)
	if me := editor.do("GET", "/api/v1/me", nil, 200)["active_tenant"].(map[string]any); me["discovery"] != true {
		t.Fatal("chi possiede una Discovery non la vede più nel menu")
	}
}
