//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

func newSignerScene(t *testing.T) *signerScene { return newSignerSceneWith(t, true) }

// «Firma la Security dell'unità responsabile» e il team non ha la Security: la ricerca sale team → reparto →
// direzione (livello intermedio) → organizzazione, e si ferma alla direzione anche se l'organizzazione ha la sua.
func TestScenarioSignerClimbsThreeLevels(t *testing.T) {
	s := newSignerScene(t)
	secOrg := s.e.addPerson("secorg", tenant.MemberInput{Roles: []string{"viewer"}})
	secDiv := s.e.addPerson("secdiv", tenant.MemberInput{Roles: []string{"viewer"}})
	s.e.users["admin"].do("POST", "/api/v1/admin/roles/"+s.roleID+"/assignments", map[string]any{"member_id": secOrg.member}, http.StatusCreated)
	s.assignSecurity(s.division, secDiv)

	id := s.request(t, "Firma con carta")
	s.e.move("dm1", id, "Approvazione", "")
	lv, un := s.level(t, s.stepOf(id))
	if lv != "unit_sub" || un != s.division {
		t.Fatalf("livello atteso la direzione (unit_sub), trovato %q %q", lv, un)
	}
	if !s.inInbox(secDiv, id) || s.inInbox(secOrg, id) {
		t.Fatalf("firma la Security della direzione e non quella dell'organizzazione: secdiv %v, secorg %v", s.inInbox(secDiv, id), s.inInbox(secOrg, id))
	}
}

// Chi ha preparato l'oggetto ed è l'unico a poter firmare a quel livello non firma (separazione dinamica) e
// il passo passa al livello sopra: qui il Security del team è chi invia la richiesta, quindi firma quello del reparto.
func TestScenarioPreparerOnlySignerGoesUp(t *testing.T) {
	s := newSignerScene(t)
	secDept := s.e.addPerson("secdept", tenant.MemberInput{Roles: []string{"viewer"}})
	s.assignSecurity(s.team, s.e.users["dm1"])
	s.assignSecurity(s.dept, secDept)

	id := s.request(t, "Firma con carta")
	s.e.move("dm1", id, "Approvazione", "")
	step := s.stepOf(id)
	s.e.users["dm1"].do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	if !s.inInbox(secDept, id) {
		lv, un := s.level(t, step)
		t.Fatalf("il Security del reparto non ha il passo in casella (livello fotografato %q %q)", lv, un)
	}
	if lv, un := s.level(t, step); lv != "unit_sub" || un != s.dept {
		t.Fatalf("livello dopo la salita: %q %q, atteso il reparto", lv, un)
	}
	shown := s.e.users["admin"].do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["approvals"].([]any)[0].(map[string]any)["steps"].([]any)[0].(map[string]any)
	if shown["climbed_from"] != "unit" || shown["climbed_from_unit"] == nil {
		t.Fatalf("il passo deve dire da dove è salito: %v %v", shown["climbed_from"], shown["climbed_from_unit"])
	}
	var audited int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = 'approval.step.climbed' and entity_id = $2`,
		s.e.ten.TenantID, step).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("registro della salita: %d (%v)", audited, err)
	}
	secDept.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
}

// Con il controllo di copertura attivo, l'invio non si rifiuta se al livello più vicino firma solo chi invia
// ma al livello sopra c'è chi può firmare: il passo salirà lì.
func TestScenarioCoverageSeesClimb(t *testing.T) {
	s := newSignerScene(t)
	secDept := s.e.addPerson("secdept", tenant.MemberInput{Roles: []string{"viewer"}})
	s.assignSecurity(s.team, s.e.users["dm1"])
	s.assignSecurity(s.dept, secDept)
	if _, err := testDB.Owner.Exec(context.Background(), `insert into responsibility_rules (tenant_id, rules) values ($1, '{"coverage": true}')
		on conflict (tenant_id) do update set rules = excluded.rules`, s.e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	id := s.request(t, "Firma con carta")
	s.e.move("dm1", id, "Approvazione", "")
	if !s.inInbox(secDept, id) {
		t.Fatal("il passo doveva aprirsi e salire al Security del reparto")
	}
}

func scenarioDay(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }

// Mario (Security del reparto) è assente e lo sostituisce Anna. Le firme di Mario su oggetti preparati da altri le fa
// Anna «per conto di Mario»; l'oggetto che ha preparato lei non lo firma e il passo va al livello sopra (la direzione).
func TestScenarioSubstituteWhoPreparedDoesNotSign(t *testing.T) {
	s := newSignerScene(t)
	mario := s.e.addPerson("mario", tenant.MemberInput{Roles: []string{"viewer"}})
	secDiv := s.e.addPerson("secdiv", tenant.MemberInput{Roles: []string{"viewer"}})
	anna := s.e.users["dm1"]
	s.assignSecurity(s.dept, mario)
	s.assignSecurity(s.division, secDiv)
	mario.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": anna.member, "scope": "approvals",
		"from": scenarioDay(0), "to": scenarioDay(3), "note": "ferie"}, http.StatusCreated)

	// Oggetto preparato da un'altra persona: Anna firma al posto di Mario e il registro lo dice.
	other := s.request(t, "Firma con carta")
	s.e.move("dm2", other, "Approvazione", "")
	stepOther := s.stepOf(other)
	var onBehalf string
	for _, it := range anna.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["element_id"] == other {
			onBehalf, _ = m["on_behalf_of"].(string)
		}
	}
	if onBehalf != "Mario" {
		t.Fatalf("la firma di Mario deve stare nella casella di Anna «per conto di Mario»: %q", onBehalf)
	}
	anna.do("POST", "/api/v1/approvals/steps/"+stepOther+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	var auditFor string
	if err := testDB.Owner.QueryRow(context.Background(), `select coalesce(payload->>'on_behalf_of', '') from audit_log
		where tenant_id = $1 and action = 'approval.decision' and entity_id = $2`, s.e.ten.TenantID, stepOther).Scan(&auditFor); err != nil || auditFor != mario.member {
		t.Fatalf("registro della decisione: on_behalf_of %q (%v)", auditFor, err)
	}

	// Oggetto preparato da Anna: lei non firma.
	own := s.request(t, "Firma biometrica")
	s.e.move("dm1", own, "Approvazione", "")
	stepOwn := s.stepOf(own)
	anna.do("POST", "/api/v1/approvals/steps/"+stepOwn+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	if s.inInbox(anna, own) {
		t.Fatal("Anna non deve avere in casella l'oggetto che ha preparato")
	}
	if !s.inInbox(secDiv, own) {
		t.Fatal("il passo doveva passare al Security della direzione")
	}
}

// Il sostituto del sostituto non subentra (un solo livello): se Anna, che sostituisce Mario, è assente a sua volta
// e nomina Carla, Carla non firma le approvazioni di Mario.
func TestScenarioSubstituteOfSubstituteDoesNotTakeOver(t *testing.T) {
	s := newSignerScene(t)
	mario := s.e.addPerson("mario", tenant.MemberInput{Roles: []string{"viewer"}})
	carla := s.e.addPerson("carla", tenant.MemberInput{Roles: []string{"viewer"}})
	anna := s.e.users["anna"]
	s.assignSecurity(s.dept, mario)
	mario.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": anna.member, "scope": "approvals",
		"from": scenarioDay(0), "to": scenarioDay(3)}, http.StatusCreated)
	// Anna si assenta mentre sostituisce Mario: la nomina è accettata con un avviso.
	anna.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": carla.member, "scope": "approvals",
		"from": scenarioDay(0), "to": scenarioDay(3)}, http.StatusCreated)

	id := s.request(t, "Firma con carta")
	s.e.move("dm1", id, "Approvazione", "")
	step := s.stepOf(id)
	if !s.inInbox(anna, id) {
		t.Fatal("Anna, sostituta di Mario, deve avere il passo")
	}
	if s.inInbox(carla, id) {
		t.Fatal("Carla, sostituta della sostituta, non deve avere il passo")
	}
	carla.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
}
