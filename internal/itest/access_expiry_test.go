//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

// Un ruolo o un'appartenenza a un gruppo scaduti non valgono più dalla richiesta
// successiva, anche se il job che li rimuove non è ancora passato.
func TestExpiredRoleAndGroupStopAtNextRequest(t *testing.T) {
	e := newAdminEnv(t)
	ctx := context.Background()
	d := needDB(t)
	perms := func(u *user) []any {
		return cList(cObj(u.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["permissions"])
	}

	direct := e.createMember("direct", "finance")
	if !slices.Contains(perms(direct), any("finance.write")) {
		t.Fatal("prima della scadenza il ruolo diretto deve valere")
	}
	if _, err := d.Owner.Exec(ctx, `update role_assignments set expires_at = now() - interval '1 minute'
		where member_id = $1`, direct.member); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(perms(direct), any("finance.write")) {
		t.Fatal("un ruolo scaduto vale ancora")
	}

	viaGroup := e.createMember("viagroup")
	g := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Controllo di gestione"}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]any{"member_id": viaGroup.member}, http.StatusNoContent)
	e.admin.do("POST", "/api/v1/admin/roles/"+e.roleID("finance")+"/assignments", map[string]any{"group_id": g}, http.StatusCreated)
	if !slices.Contains(perms(viaGroup), any("finance.write")) {
		t.Fatal("prima della scadenza il ruolo del gruppo deve valere")
	}
	if _, err := d.Owner.Exec(ctx, `update group_members set expires_at = now() - interval '1 minute'
		where member_id = $1`, viaGroup.member); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(perms(viaGroup), any("finance.write")) {
		t.Fatal("un'appartenenza scaduta porta ancora i ruoli del gruppo")
	}
}
