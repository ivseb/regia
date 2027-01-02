//go:build devtools

package itest

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

// I filtri di «Persone» valgono su tutta l'organizzazione: li applica il server, non l'elenco già arrivato.
func TestPeopleFiltersReadTheWholeOrganization(t *testing.T) {
	e := newAdminEnv(t)
	ctx := context.Background()
	const word = "Filtrata"
	add := func(name string) string {
		return e.admin.do("POST", "/api/v1/admin/members", map[string]any{
			"email": e.email(name), "display_name": word + " " + name, "mode": "invite"}, http.StatusCreated)["member_id"].(string)
	}
	parent := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": word + " direzione", "kind": "division"}, http.StatusCreated)["id"].(string)
	child := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": word + " ufficio", "kind": "department", "parent_id": parent}, http.StatusCreated)["id"].(string)
	inChild, grouped, alone := add("sotto"), add("gruppo"), add("sola")
	pmo := e.groupID("PMO")
	for _, q := range []struct {
		sql string
		arg []any
	}{
		{`insert into unit_members (tenant_id, unit_id, member_id) select tenant_id, $1, id from members where id = $2`, []any{child, inChild}},
		{`insert into group_members (tenant_id, group_id, member_id) select tenant_id, $1, id from members where id = $2`, []any{pmo, grouped}},
		{`update members set status = 'suspended', suspended_source = 'admin' where id = $1`, []any{alone}},
	} {
		if _, err := needDB(t).Owner.Exec(ctx, q.sql, q.arg...); err != nil {
			t.Fatal(err)
		}
	}
	found := func(filter string) []string {
		out := []string{}
		res := e.admin.do("GET", "/api/v1/admin/members?q="+word+filter, nil, http.StatusOK)
		if res["more"] != false {
			t.Fatalf("%s: the list is not cut, yet more = %v", filter, res["more"])
		}
		for _, it := range res["items"].([]any) {
			if id := it.(map[string]any)["id"].(string); id == inChild || id == grouped || id == alone {
				out = append(out, id)
			}
		}
		return out
	}
	for _, c := range []struct {
		filter string
		want   []string
	}{
		{"", []string{inChild, grouped, alone}},
		{"&unit=" + parent, []string{inChild}},
		{"&unit=" + child, []string{inChild}},
		{"&group=" + pmo, []string{grouped}},
		{"&group=none", []string{inChild, alone}},
		{"&status=suspended", []string{alone}},
		{"&group=none&unit=" + parent, []string{inChild}},
	} {
		got := found(c.filter)
		slices.Sort(got)
		slices.Sort(c.want)
		if !slices.Equal(got, c.want) {
			t.Errorf("filter %q: %v, want %v", c.filter, got, c.want)
		}
	}
	e.admin.do("GET", "/api/v1/admin/members?unit=nonsense", nil, http.StatusNotFound)
}
