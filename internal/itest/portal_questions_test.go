//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
)

// TestPortalQuestionsForMe: chi entra solo dal portale trova le domande che gli hanno affidato e risponde. Di una richiesta
// che non può vedere non sa niente, nemmeno il titolo.
func TestPortalQuestionsForMe(t *testing.T) {
	e := newDpEnv(t, "portq")
	email := "solo@" + e.slug + ".test"
	if _, err := tenant.AddMember(context.Background(), needDB(t), tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: "Solo portale",
		Password: testPassword, MemberType: "requester", Roles: []string{"requester"}}); err != nil {
		t.Fatal(err)
	}
	admin, solo := e.users["admin"], login(t, e.srv.URL, email, testPassword)
	id := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Registro dei fornitori"}, http.StatusCreated)["id"].(string)
	list := "/api/v1/demand/requests/" + id + "/questions"
	ask := func(question, member string) {
		t.Helper()
		admin.do("POST", list, map[string]any{"question": question, "member_id": member}, http.StatusNoContent)
	}
	forMe := func(u *user) []any {
		t.Helper()
		return u.do("GET", "/api/v1/demand/questions", nil, http.StatusOK)["items"].([]any)
	}
	answer := func(question string, status int) {
		t.Helper()
		row := rowWith(admin.do("GET", list, nil, http.StatusOK)["items"], "question", question)
		solo.do("PUT", "/api/v1/demand/questions/"+row["id"].(string)+"/answer", map[string]any{"answer": "Ogni mese"}, status)
	}
	ask("Ogni quanto si aggiorna?", solo.member)
	ask("Chi lo tiene?", e.users["membro"].member)
	if got := forMe(solo); len(got) != 0 {
		t.Fatalf("la richiesta non si vede, la domanda neppure: %v", got)
	}
	answer("Ogni quanto si aggiorna?", http.StatusNotFound)

	// Con un ruolo sulla richiesta la vede, anche se nel portale non è fra le sue.
	admin.do("PUT", "/api/v1/elements/"+id+"/stakeholders/it_contact", map[string]any{"member_id": solo.member}, http.StatusOK)
	solo.do("GET", "/api/v1/portal/requests/"+id, nil, http.StatusNotFound)
	ask("Da quando serve?", solo.member)
	got := forMe(solo)
	if len(got) != 1 {
		t.Fatal(got)
	}
	item := got[0].(map[string]any)
	asked := item["questions"].([]any)
	first := asked[0].(map[string]any)
	if item["title"] != "Registro dei fornitori" || item["key"] == "" || len(asked) != 2 || first["question"] != "Ogni quanto si aggiorna?" ||
		first["id"] == "" || first["asked_by"] == "" || first["asked_at"] == nil {
		t.Fatal(item)
	}
	if n := rowWith(solo.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"], "kind", "referent"); n == nil || n["element_key"] != item["key"] {
		t.Fatal("manca l'avviso della domanda", n)
	}
	answer("Ogni quanto si aggiorna?", http.StatusNoContent)
	if got := forMe(solo); len(got[0].(map[string]any)["questions"].([]any)) != 1 {
		t.Fatal(got)
	}
	answer("Da quando serve?", http.StatusNoContent)
	if got := forMe(solo); len(got) != 0 {
		t.Fatalf("dopo l'ultima risposta non resta niente: %v", got)
	}
}
