//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/tenant"
)

// signerScene prepara un ambiente «Da fare» in cui l'approvazione chiede il ruolo «Security», assegnabile
// sull'organizzazione e sulle unità, e un albero direzione → reparto → team con il team responsabile.
type signerScene struct {
	e                    *todoEnv
	roleID               string
	division, dept, team string
}

func newSignerScene(t *testing.T) *signerScene { return newSignerSceneWith(t, true) }

// newSignerSceneWith: con withPolicy falso l'approvazione resta quella di serie, che chiede lo sponsor.
func newSignerSceneWith(t *testing.T, withPolicy bool) *signerScene {
	t.Helper()
	e := newTodoEnv(t)
	ctx := context.Background()
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into roles (tenant_id, key, name, permissions, scopes)
			values (app_tenant(), 'security_sign', 'Security', '{element.read}', '{org,unit,object}')`)
		return err
	})
	s := &signerScene{e: e}
	e.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select id::text from roles where key = 'security_sign'`).Scan(&s.roleID)
	})
	if withPolicy {
		s.securityPolicy()
	}
	admin := e.users["admin"]
	unit := func(name, kind, parent string) string {
		return admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": kind, "parent_id": parent}, http.StatusCreated)["id"].(string)
	}
	s.division = unit("Direzione prodotti", "division", "")
	s.dept = unit("Reparto pagamenti", "department", s.division)
	s.team = admin.do("POST", "/api/v1/teams", map[string]any{"name": "Team core", "parent_id": s.dept}, http.StatusCreated)["id"].(string)
	return s
}

// securityPolicy fa chiedere alla fase «Approvazione» il ruolo «Security» (un solo passo).
func (s *signerScene) securityPolicy() {
	rules, _ := json.Marshal([]any{map[string]any{"when": map[string]any{}, "steps": []any{
		map[string]any{"approvers": []any{map[string]any{"role": "security_sign"}}},
	}}})
	s.e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `update approval_policies set rules = jsonb_set(rules, '{rules}', $1::jsonb) where stage = 'Approvazione'`, string(rules))
		return err
	})
}

// request porta una richiesta fino a Prioritizzazione, con il budget approvato e il team come unità responsabile.
func (s *signerScene) request(t *testing.T, title string) string {
	t.Helper()
	id := s.e.toPrioritization(title)
	budgetApprovato(t, id)
	s.e.users["admin"].do("PUT", "/api/v1/elements/"+id+"/unit", map[string]any{"unit_id": s.team, "reason": "Lo gestisce il team core"}, http.StatusNoContent)
	return id
}

func (s *signerScene) assignSecurity(unitID string, who *user) {
	s.e.users["admin"].do("POST", "/api/v1/org/units/"+unitID+"/assignments",
		map[string]any{"role_id": s.roleID, "member_id": who.member, "reason": "Security dell'unità"}, http.StatusCreated)
}

func (s *signerScene) inInbox(who *user, id string) bool {
	for _, it := range who.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if it.(map[string]any)["element_id"] == id {
			return true
		}
	}
	return false
}

func (s *signerScene) stepOf(id string) string {
	return s.e.users["admin"].do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["approvals"].([]any)[0].(map[string]any)["steps"].([]any)[0].(map[string]any)["id"].(string)
}

func (s *signerScene) level(t *testing.T, step string) (string, string) {
	t.Helper()
	var lv, un string
	if err := testDB.Owner.QueryRow(context.Background(), `select coalesce(approver_level, ''), coalesce(approver_level_unit_id::text, '') from approval_steps where id = $1`, step).Scan(&lv, &un); err != nil {
		t.Fatal(err)
	}
	return lv, un
}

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
