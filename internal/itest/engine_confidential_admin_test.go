//go:build devtools

package itest

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"regia/internal/platform/tenant"
)

// Chi amministra apre una richiesta riservata di cui non è nel pubblico solo d'ufficio: la prima volta il server
// chiede perché, l'apertura resta nella storia della richiesta e va in riesame a un altro amministratore, che la
// chiude; chi è nel pubblico la apre senza motivazione e l'amministratore non la richiede a ogni apertura.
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
	if c := errCode(t, e.admin, "GET", "/api/v1/elements/"+key, nil, http.StatusUnprocessableEntity); c != "validation.by_admin_reason" {
		t.Fatalf("senza motivazione l'amministratore non apre la riservata: %q", c)
	}
	e.admin.withReason("GET", "/api/v1/elements/"+key, nil, url.QueryEscape("Verifica richiesta dal collegio sindacale"), http.StatusOK)
	e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)

	hist := e.admin.do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)
	found := false
	for _, a := range list(hist["items"]) {
		if m := a.(map[string]any); m["kind"] == "by_admin" && m["field_key"] == "confidential.read" {
			found = true
		}
	}
	if !found {
		t.Fatalf("l'apertura d'ufficio deve restare nella storia: %v", hist)
	}

	org := admin2.do("GET", "/api/v1/admin/responsibilities", nil, http.StatusOK)
	var review string
	for _, r := range list(org["reviews"]) {
		if m := r.(map[string]any); m["action"] == "confidential.read" {
			review = m["id"].(string)
		}
	}
	if review == "" {
		t.Fatalf("l'apertura d'ufficio va in riesame a un altro amministratore: %v", org["reviews"])
	}
	admin2.do("POST", "/api/v1/admin/responsibilities", map[string]any{"action": "review", "id": review, "note": "Motivo coerente con la verifica"}, http.StatusOK)
}
