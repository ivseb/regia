//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/platform/tenant"
)

// Il PM di un reparto lavora sulle story dei team del reparto e aiuta il collega con lo stesso
// incarico; il PM di un altro reparto non le vede, né dalla scheda né dalla ricerca né dalla board.
func TestUnitAssignmentCoversItsSubtreeOnly(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := testDB.Owner.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	unit := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	payments, claims := unit("Reparto pagamenti"), unit("Reparto sinistri")
	teamSpace := func(name, parent string) string {
		id := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": name, "parent_id": parent}, http.StatusCreated)["id"].(string)
		var key string
		if err := testDB.Owner.QueryRow(ctx, `select s.key from spaces s join org_units t on t.space_id = s.id where t.id = $1`, id).Scan(&key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	core, settle := teamSpace("Core", payments), teamSpace("Liquidazioni", claims)
	pm := func(name, unitID string) *user {
		email := name + "@" + e.slug + ".test"
		if _, err := tenant.AddMember(ctx, testDB, tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: name, Password: testPassword}); err != nil {
			t.Fatal(err)
		}
		exec(`insert into role_assignments (tenant_id, role_id, member_id, unit_id)
			select m.tenant_id, r.id, m.id, $2 from members m join roles r on r.tenant_id = m.tenant_id and r.key = 'editor'
			where m.email = $1`, email, unitID)
		return login(t, e.url, email, testPassword)
	}
	mario, anna, laura := pm("mario", payments), pm("anna", payments), pm("laura", claims)

	story := e.admin.do("POST", "/api/v1/work/spaces/"+core+"/items", map[string]any{"type": "story", "title": "Bonifico istantaneo"}, http.StatusCreated)
	key := story["key"].(string)
	e.admin.do("POST", "/api/v1/work/spaces/"+settle+"/items", map[string]any{"type": "story", "title": "Perizia online"}, http.StatusCreated)

	el := mario.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)
	el = mario.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Bonifico istantaneo v2"}, http.StatusOK)
	anna.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Bonifico istantaneo v3"}, http.StatusOK)

	laura.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	laura.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"].(float64) + 1, "title": "Intrusione"}, http.StatusNotFound)
	if found := laura.doRaw("GET", "/api/v1/elements?q=bonifico", nil).body; strings.Contains(found, key) {
		t.Fatalf("la ricerca mostra una story di un altro reparto: %s", found)
	}
	if found := laura.doRaw("GET", "/api/v1/elements?q=perizia", nil).body; !strings.Contains(found, "Perizia online") {
		t.Fatalf("la ricerca non mostra le story del proprio reparto: %s", found)
	}
	if board := laura.doRaw("GET", "/api/v1/work/spaces/"+core+"/board", nil).body; strings.Contains(board, key) {
		t.Fatalf("la board di un altro reparto mostra le sue story: %s", board)
	}
	if board := mario.doRaw("GET", "/api/v1/work/spaces/"+core+"/board", nil).body; !strings.Contains(board, key) {
		t.Fatalf("la board del proprio team non mostra le sue story: %s", board)
	}
}
