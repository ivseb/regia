//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

// Un ruolo con il solo tenant.admin passa ogni controllo come l'amministratore del tenant: legge il lavoro,
// anche in uno spazio riservato, e il suo profilo dice "*" all'interfaccia.
func TestTenantAdminHoldsEverything(t *testing.T) {
	e := newTracEnv(t)
	key := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Pagina riservata"}, http.StatusCreated)["key"].(string)
	if _, err := testDB.Owner.Exec(context.Background(), `update spaces set settings = settings || '{"access":"restricted"}' where key = 'WEB' and tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	u := unitMember(t, e, "gestore")
	u.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	role := e.admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Solo amministrazione", "permissions": []string{"tenant.admin"}}, http.StatusCreated)["id"].(string)
	e.admin.do("POST", "/api/v1/admin/roles/"+role+"/assignments", map[string]any{"member_id": u.member}, http.StatusCreated)
	u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	me := u.do("GET", "/api/v1/me", nil, http.StatusOK)
	perms := cList(me["active_tenant"].(map[string]any)["permissions"])
	if !slices.Contains(perms, any("*")) {
		t.Fatalf("tenant.admin non vale \"*\": %v", perms)
	}
}
