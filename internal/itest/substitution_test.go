//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"
)

// Chi sostituisce per «tutto» ha per il periodo gli incarichi del titolare, sull'organizzazione e
// sugli elementi, ma non i poteri d'amministratore; chi sostituisce per le approvazioni no.
func TestSubstituteHoldsAssignmentsButNotAdmin(t *testing.T) {
	e := newAdminEnv(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := needDB(t).Owner.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Riordino fornitori"}, http.StatusCreated)
	id, key := req["id"].(string), req["key"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true}, http.StatusOK)

	holder := e.createMember("titolare", "finance", "tenant_admin")
	exec(`insert into role_assignments (tenant_id, element_id, role_id, member_id)
		select tenant_id, $1, id, $2 from roles where key = 'demand_manager' and tenant_id = (select tenant_id from elements where id = $1)`, id, holder.member)
	onApprovals := e.createMember("perapprovare", "viewer")
	onAll := e.createMember("pertutto", "viewer")
	today, until := time.Now().Format("2006-01-02"), time.Now().AddDate(0, 0, 5).Format("2006-01-02")

	first := holder.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": onApprovals.member, "scope": "approvals", "from": today, "to": until}, http.StatusCreated)
	perms := func(u *user) []any {
		return cList(cObj(u.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["permissions"])
	}
	if slices.Contains(perms(onApprovals), any("finance.write")) {
		t.Fatal("chi sostituisce per le approvazioni riceve i ruoli del titolare")
	}
	onApprovals.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)

	holder.do("DELETE", "/api/v1/me/delegations/"+cObj(first["delegation"])["id"].(string), nil, http.StatusNoContent)
	onAll.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	second := holder.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": onAll.member, "scope": "all", "from": today, "to": until}, http.StatusCreated)
	got := perms(onAll)
	if !slices.Contains(got, any("finance.write")) {
		t.Fatalf("chi sostituisce per «tutto» non ha i ruoli del titolare: %v", got)
	}
	if slices.Contains(got, any("tenant.admin")) || slices.Contains(got, any("*")) {
		t.Fatalf("chi sostituisce riceve i poteri d'amministratore: %v", got)
	}
	onAll.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)

	// Finita la sostituzione, tutto torna come prima.
	holder.do("DELETE", "/api/v1/me/delegations/"+cObj(second["delegation"])["id"].(string), nil, http.StatusNoContent)
	if slices.Contains(perms(onAll), any("finance.write")) {
		t.Fatal("la sostituzione revocata dà ancora i ruoli del titolare")
	}
	onAll.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
}
