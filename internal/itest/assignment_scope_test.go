//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

// Un incarico vale solo nel suo ambito: un ruolo dato su un elemento non porta i suoi permessi
// nel resto dell'organizzazione. E un'unità può tenere un incarico: chi ne fa parte lo ha.
func TestAssignmentScopeAndUnitHolder(t *testing.T) {
	e := newAdminEnv(t)
	d := needDB(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Owner.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo archivio contratti"}, http.StatusCreated)
	id, key := req["id"].(string), req["key"].(string)

	// Il ruolo «finanza» sull'organizzazione dà finance.write; dato sulla sola richiesta, no.
	onOne := e.createMember("unasola", "viewer")
	exec(`insert into role_assignments (tenant_id, element_id, role_id, member_id)
		select tenant_id, $1, id, $2 from roles where key = 'finance' and tenant_id = (select tenant_id from elements where id = $1)`, id, onOne.member)
	perms := cList(cObj(onOne.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["permissions"])
	if slices.Contains(perms, any("finance.write")) {
		t.Fatalf("un ruolo su un elemento vale per tutta l'organizzazione: %v", perms)
	}

	// La richiesta diventa riservata: la vede chi ha un incarico, anche attraverso la sua unità.
	e.admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true}, http.StatusOK)
	inUnit := e.createMember("nellunita", "viewer")
	inUnit.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	unit := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Ufficio acquisti"}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/org/units/"+unit+"/members/"+inUnit.member, map[string]any{"role": "member"}, http.StatusOK)
	exec(`insert into role_assignments (tenant_id, element_id, role_id, holder_unit_id)
		select tenant_id, $1, id, $2 from roles where key = 'demand_manager' and tenant_id = (select tenant_id from elements where id = $1)`, id, unit)
	inUnit.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)

	// Uscito dall'unità, non la vede più.
	e.admin.do("DELETE", "/api/v1/org/units/"+unit+"/members/"+inUnit.member, nil, http.StatusNoContent)
	inUnit.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
}
