//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"testing"

	"regia/internal/platform/tenant"
)

// Quando una persona lascia l'azienda l'elenco unico delle consegne comprende le firme in attesa, da riassegnare
// prima della sospensione: prima la firma nominale dello sponsor, poi quella che spetta per ruolo (Security del reparto).
func TestScenarioHandoverListsPendingSignatures(t *testing.T) {
	s := newSignerSceneWith(t, false)
	admin := s.e.users["admin"]
	sponsor, anna := s.e.users["spo"], s.e.users["anna"]
	items := func(who *user) []any {
		return cList(admin.do("GET", "/api/v1/admin/members/"+who.member+"/handover", nil, http.StatusOK)["items"])
	}
	hasStep := func(who *user, step string) bool {
		return slices.ContainsFunc(items(who), func(v any) bool { return cObj(v)["kind"] == "approval" && cObj(v)["id"] == step })
	}

	// Firma dello sponsor: il passo spetta al ruolo sulla richiesta, che l'elenco mostra come ruolo da passare.
	id := s.request(t, "Firma con carta")
	s.e.move("dm1", id, "Approvazione", "")
	var key string
	for _, v := range items(sponsor) {
		if cObj(v)["kind"] == "role" && cObj(v)["role"] == "sponsor" && cObj(v)["id"] == id {
			key, _ = cObj(v)["key"].(string)
		}
	}
	if key == "" || !s.inInbox(sponsor, id) {
		t.Fatalf("la richiesta in firma allo sponsor non è tra le consegne: %v", items(sponsor))
	}
	admin.do("PUT", "/api/v1/elements/"+key+"/stakeholders/sponsor", map[string]any{"member_id": anna.member, "reason": "Lo sponsor lascia l'azienda"}, http.StatusOK)
	if !s.inInbox(anna, id) || s.inInbox(sponsor, id) {
		t.Fatalf("firma passata ad Anna: anna %v, sponsor %v", s.inInbox(anna, id), s.inInbox(sponsor, id))
	}

	// Firma per ruolo: il Security del reparto ha un passo aperto per il ruolo, non per nome.
	s.securityPolicy()
	mario := s.e.addPerson("mario", tenant.MemberInput{Roles: []string{"viewer"}})
	s.assignSecurity(s.dept, mario)
	second := s.request(t, "Firma biometrica")
	s.e.move("dm1", second, "Approvazione", "")
	roleStep := s.stepOf(second)
	if !s.inInbox(mario, second) {
		t.Fatal("il Security del reparto deve avere il passo in casella")
	}
	admin.do("POST", "/api/v1/admin/members/"+sponsor.member+"/suspend", nil, http.StatusNoContent)
	if !hasStep(mario, roleStep) {
		t.Fatalf("la firma che spetta per ruolo, di cui Mario è l'unico, è tra le sue consegne: %v", items(mario))
	}
	// Le consegne la passano ad Anna, che la trova in casella.
	admin.do("POST", "/api/v1/admin/members/"+mario.member+"/handover", map[string]any{"to": anna.member, "kinds": []string{"approval"}, "reason": "Mario cambia ruolo"}, http.StatusOK)
	if !s.inInbox(anna, second) || hasStep(mario, roleStep) {
		t.Fatalf("la firma per ruolo passa ad Anna: anna %v, ancora a Mario %v", s.inInbox(anna, second), hasStep(mario, roleStep))
	}
}
