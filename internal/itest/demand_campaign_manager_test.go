//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
	"regia/migrations"
)

// Le campagne le gestisce chi segue la domanda: il ruolo «Gestore delle campagne» nasce assegnato al gruppo «Demand
// management», e da lì si può togliere. Chi modifica le richieste e basta non le crea; chi governa il portafoglio sì.
func TestDemandManagementRunsCampaigns(t *testing.T) {
	c := newCampEnv(t)
	editor := c.e.member("soloeditor", tenant.MemberInput{Roles: []string{"editor"}})
	pmo := c.e.member("pmo", tenant.MemberInput{Roles: []string{"portfolio_manager"}})
	body := map[string]any{"fiscal_year_id": c.fy, "title": "Campagna 2027"}
	const path = "/api/v1/demand/campaigns"

	editor.do("POST", path, body, http.StatusForbidden)
	id := c.dm.do("POST", path, body, http.StatusCreated)["id"].(string)
	c.dm.do("PATCH", path+"/"+id, map[string]any{"note": "Preparata dal demand"}, http.StatusOK)
	if got := pmo.do("GET", path+"/"+id, nil, http.StatusOK); got["can_manage"] != true {
		t.Fatalf("chi governa il portafoglio gestisce le campagne: %v", got["can_manage"])
	}
	if got := editor.do("GET", path+"/"+id, nil, http.StatusOK); got["can_manage"] != false {
		t.Fatalf("chi modifica soltanto le legge: %v", got["can_manage"])
	}

	// L'organizzazione toglie il ruolo al gruppo: la scelta resta.
	const holders = ` from role_assignments ra using roles r, groups g where ra.tenant_id = $1 and r.id = ra.role_id and r.key = 'campaign_manager' and g.id = ra.group_id and g.name = 'Demand management'`
	c.exec(`delete` + holders)
	c.dm.do("PATCH", path+"/"+id, map[string]any{"note": "x"}, http.StatusForbidden)

	// Un'organizzazione nata prima del ruolo lo riceve dalla migrazione, una volta sola.
	c.exec(`delete from roles where tenant_id = $1 and key = 'campaign_manager'`)
	sql, err := migrations.FS.ReadFile("0647_campaign_manager.sql")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := testDB.Owner.Exec(context.Background(), string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from role_assignments ra join roles r on r.id = ra.role_id and r.tenant_id = ra.tenant_id
		join groups g on g.id = ra.group_id where ra.tenant_id = $1 and r.key = 'campaign_manager' and g.name = 'Demand management'`, c.e.tenantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("il gruppo ha il ruolo una volta: %d %v", n, err)
	}
	c.dm.do("PATCH", path+"/"+id, map[string]any{"note": "Di nuovo"}, http.StatusOK)
}
