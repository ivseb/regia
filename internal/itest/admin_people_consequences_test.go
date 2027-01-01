//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// Prima di eliminare un ruolo si sa quante persone lo perdono, contate una volta sola per qualunque strada lo abbiano,
// e quali unità lo danno a chi ne fa parte.
func TestRoleReachCountsPeopleOnce(t *testing.T) {
	e := newAdminEnv(t)
	role := e.admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Revisore", "permissions": []string{"element.read"}}, http.StatusCreated)["id"].(string)
	path := "/api/v1/admin/roles/" + role
	if got := e.admin.do("GET", path+"/reach", nil, http.StatusOK); got["people"] != float64(0) || len(cList(got["units"])) != 0 {
		t.Fatalf("ruolo senza nessuno: %v", got)
	}
	both, grouped, inUnit := e.createMember("diretta", "viewer"), e.createMember("digruppo", "viewer"), e.createMember("direparto", "viewer")
	g := e.admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Revisori"}, http.StatusCreated)["id"].(string)
	for _, m := range []string{both.member, grouped.member} {
		e.admin.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]any{"member_id": m}, http.StatusNoContent)
	}
	e.admin.do("POST", path+"/assignments", map[string]any{"group_id": g}, http.StatusCreated)
	e.admin.do("POST", path+"/assignments", map[string]any{"member_id": both.member}, http.StatusCreated)
	unit := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto controlli", "kind": "department"}, http.StatusCreated)["id"].(string)
	e.admin.do("PATCH", "/api/v1/org/units/"+unit, map[string]any{"member_role_id": role}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/org/units/"+unit+"/members/"+inUnit.member, map[string]any{"role": "member"}, http.StatusOK)

	got := e.admin.do("GET", path+"/reach", nil, http.StatusOK)
	if got["people"] != float64(3) || fmt.Sprint(got["units"]) != "[Reparto controlli]" {
		t.Fatalf("a chi arriva il ruolo: %v", got)
	}
	both.do("GET", path+"/reach", nil, http.StatusForbidden)
}

// Prima di archiviare un'unità si vede che cosa contiene: le unità attive sotto, che la bloccano, il lavoro aperto e,
// per chi legge i conti, i soldi dei periodi non chiusi.
func TestUnitContentsBeforeArchiving(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	unit := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto sinistri", "kind": "department"}, http.StatusCreated)["id"].(string)
	path := "/api/v1/org/units/" + unit
	_, story := teamStory(t, e, "Periti", unit, "Perizie a distanza")
	spExec(t, `update elements set unit_id = $1 where id = $2`, unit, elementID(t, e.admin, story))
	var period string
	if err := testDB.Owner.QueryRow(ctx, `with y as (insert into fiscal_years (tenant_id, name, start_date, end_date) values ($1, '2031', '2031-01-01', '2031-12-31') returning id)
		insert into budget_periods (tenant_id, fiscal_year_id, name, ordinal, start_date, end_date) select $1, id, '2031', 1, '2031-01-01', '2031-12-31' from y returning id::text`,
		e.tenantID).Scan(&period); err != nil {
		t.Fatal(err)
	}
	node := func(sql string, args ...any) (id string) {
		t.Helper()
		if err := testDB.Owner.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		spExec(t, `insert into budget_movements (tenant_id, period_id, allocation_id, batch_id, kind, amount_cents)
			values ($1, $2, $3, gen_random_uuid(), 'initial', 12000000)`, e.tenantID, period, id)
		return id
	}
	root := node(`insert into budget_allocations (tenant_id, period_id, kind) values ($1, $2, 'root') returning id::text`, e.tenantID, period)
	node(`insert into budget_allocations (tenant_id, period_id, parent_id, kind, org_unit_id) values ($1, $2, $3, 'unit', $4) returning id::text`, e.tenantID, period, root, unit)

	got := e.admin.do("GET", path+"/contents", nil, http.StatusOK)
	if fmt.Sprint(got["children"]) != "[Periti]" || got["open_work"] != float64(1) {
		t.Fatalf("contenuto dell'unità: %v", got)
	}
	if b := cList(got["budgets"]); len(b) != 1 || cObj(b[0])["period"] != "2031" || cObj(b[0])["amount_cents"] != float64(12000000) {
		t.Fatalf("soldi dell'unità: %v", got["budgets"])
	}
	// Il blocco annunciato è quello che il server applica davvero.
	e.admin.do("PATCH", path, map[string]any{"archived": true}, http.StatusUnprocessableEntity)
	unitMember(t, e, "curioso").do("GET", path+"/contents", nil, http.StatusForbidden)
}

// Il numero di applicazioni mostrato prima di archiviare un team è quello che lo blocca: le eliminate non contano.
func TestTeamApplicationsCountMatchesArchiveBlock(t *testing.T) {
	e := newTracEnv(t)
	team := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Canali"}, http.StatusCreated)["id"].(string)
	app := e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Portale", "team_id": team}, http.StatusCreated)["id"].(string)
	count := func() any {
		for _, x := range cList(e.admin.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]) {
			if cObj(x)["id"] == team {
				return cObj(x)["applications"]
			}
		}
		return nil
	}
	if count() != float64(1) {
		t.Fatalf("applicazioni del team: %v", count())
	}
	e.admin.do("POST", "/api/v1/teams/"+team+"/archive", map[string]any{"archived": true}, http.StatusUnprocessableEntity)
	spExec(t, `update elements set deleted_at = now() where id = $1`, app)
	if count() != float64(0) {
		t.Fatalf("conta un'applicazione eliminata: %v", count())
	}
	e.admin.do("POST", "/api/v1/teams/"+team+"/archive", map[string]any{"archived": true}, http.StatusNoContent)
}
