//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
)

// Chi amministra apre ogni richiesta riservata senza dire perché, anche se non è nel pubblico. Resta traccia nella storia
// della richiesta, una volta sola, e nessun altro amministratore deve riesaminare una lettura.
func TestAdminOpensConfidentialByOffice(t *testing.T) {
	e := newTracEnv(t)
	if _, err := tenant.AddMember(context.Background(), needDB(t), tenant.MemberInput{TenantSlug: e.slug, Email: "admin2@" + e.slug + ".test",
		Name: "Seconda amministratrice", Password: testPassword, Roles: []string{"tenant_admin"}}); err != nil {
		t.Fatal(err)
	}
	list := func(v any) []any { l, _ := v.([]any); return l }
	admin2 := login(t, e.url, "admin2@"+e.slug+".test", testPassword)
	br := e.ref.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Fusione con la controparte", "sponsor_id": e.ref2.member}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	e.ref.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)

	e.ref.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	// L'amministratore creato con l'organizzazione è in Demand management e PMO, parti in causa della richiesta:
	// lo si toglie, così vede la riservata solo perché amministra.
	if _, err := testDB.Owner.Exec(context.Background(), `delete from group_members where tenant_id = $1 and member_id = $2`, e.tenantID, e.admin.member); err != nil {
		t.Fatal(err)
	}
	e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)

	hist := e.admin.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)
	found := 0
	for _, a := range list(hist["items"]) {
		if m := a.(map[string]any); m["kind"] == "by_admin" && m["field_key"] == "confidential.read" {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("l'apertura deve restare nella storia una volta sola: %d, %v", found, hist)
	}

	org := admin2.do("GET", "/api/v1/admin/responsibilities", nil, http.StatusOK)
	for _, r := range list(org["reviews"]) {
		if m := r.(map[string]any); m["action"] == "confidential.read" {
			t.Fatalf("una lettura non va in riesame: %v", m)
		}
	}
}
