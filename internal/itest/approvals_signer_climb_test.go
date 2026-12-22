//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/tenant"
)

// Chi ha il ruolo per un oggetto si cerca sull'oggetto, poi sull'unità responsabile e sopra di essa, poi
// sull'organizzazione; il livello si fotografa all'apertura del passo e si ricalcola solo su richiesta.
func TestSignerClimbsTheTree(t *testing.T) {
	e := newTodoEnv(t)
	u := e.users
	ctx := context.Background()
	admin := u["admin"]

	// Il ruolo «Security» è assegnabile sull'organizzazione e sulle unità.
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into roles (tenant_id, key, name, permissions, scopes)
			values (app_tenant(), 'security_sign', 'Security', '{element.read}', '{org,unit,object}')`)
		return err
	})
	var roleID string
	e.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select id::text from roles where key = 'security_sign'`).Scan(&roleID)
	})
	rules, _ := json.Marshal([]any{map[string]any{"when": map[string]any{}, "steps": []any{
		map[string]any{"approvers": []any{map[string]any{"role": "security_sign"}}},
	}}})
	e.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update approval_policies set rules = jsonb_set(rules, '{rules}', $1::jsonb) where stage = 'Approvazione'`, string(rules))
		return err
	})

	unit := func(name, parent string) string {
		return admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department", "parent_id": parent}, http.StatusCreated)["id"].(string)
	}
	direction := unit("Direzione prodotti", "")
	dept, other := unit("Reparto pagamenti", direction), unit("Reparto sinistri", direction)
	team := unit("Team core", dept)
	secOrg := e.addPerson("secorg", tenant.MemberInput{Roles: []string{"viewer"}})
	secDept := e.addPerson("secdept", tenant.MemberInput{Roles: []string{"viewer"}})

	request := func(title string) string {
		id := e.toPrioritization(title)
		budgetApprovato(t, id)
		admin.do("PUT", "/api/v1/elements/"+id+"/unit", map[string]any{"unit_id": team, "reason": "Lo gestisce il team core"}, http.StatusNoContent)
		return id
	}
	inInbox := func(who *user, id string) bool {
		for _, s := range who.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if s.(map[string]any)["element_id"] == id {
				return true
			}
		}
		return false
	}
	stepOf := func(id string) string {
		return admin.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["approvals"].([]any)[0].(map[string]any)["steps"].([]any)[0].(map[string]any)["id"].(string)
	}
	level := func(step string) (string, string) {
		var lv, un string
		if err := testDB.Owner.QueryRow(ctx, `select coalesce(approver_level, ''), coalesce(approver_level_unit_id::text, '') from approval_steps where id = $1`, step).Scan(&lv, &un); err != nil {
			t.Fatal(err)
		}
		return lv, un
	}

	// Nessuno ha il ruolo, da nessuna parte: la richiesta non si apre e dice che manca il ruolo.
	a := request("Firma con carta")
	r := u["dm1"].doRaw("POST", "/api/v1/elements/"+a+"/transitions", map[string]any{"to": "Approvazione"})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.approval.role_missing") {
		t.Fatalf("senza nessuno col ruolo: %d %s", r.status, r.body)
	}

	// Un Security sull'organizzazione: firma lui.
	admin.do("POST", "/api/v1/admin/roles/"+roleID+"/assignments", map[string]any{"member_id": secOrg.member}, http.StatusCreated)
	e.move("dm1", a, "Approvazione", "")
	if lv, _ := level(stepOf(a)); lv != "org" || !inInbox(secOrg, a) || inInbox(secDept, a) {
		t.Fatalf("livello organizzazione: %q, secorg %v, secdept %v", lv, inInbox(secOrg, a), inInbox(secDept, a))
	}

	// Un Security sul reparto del team: per le richieste nuove firma lui e non più quello d'organizzazione.
	admin.do("POST", "/api/v1/org/units/"+dept+"/assignments", map[string]any{"role_id": roleID, "member_id": secDept.member, "reason": "Security del reparto"}, http.StatusCreated)
	b := request("Firma biometrica")
	e.move("dm1", b, "Approvazione", "")
	if lv, un := level(stepOf(b)); lv != "unit_sub" || un != dept || !inInbox(secDept, b) || inInbox(secOrg, b) {
		t.Fatalf("livello reparto: %q %q, secdept %v, secorg %v", lv, un, inInbox(secDept, b), inInbox(secOrg, b))
	}

	// Il passo già aperto non cambia da solo; lo ricalcola chi amministra, con una motivazione.
	if !inInbox(secOrg, a) || inInbox(secDept, a) {
		t.Fatal("il passo aperto è cambiato da solo con il nuovo incarico")
	}
	stepA := stepOf(a)
	u["dm1"].do("POST", "/api/v1/approvals/steps/"+stepA+"/recompute-signers", map[string]any{"reason": "Ora c'è il Security del reparto"}, http.StatusForbidden)
	admin.do("POST", "/api/v1/approvals/steps/"+stepA+"/recompute-signers", map[string]any{"reason": ""}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/approvals/steps/"+stepA+"/recompute-signers", map[string]any{"reason": "Ora c'è il Security del reparto"}, http.StatusNoContent)
	if lv, _ := level(stepA); lv != "unit_sub" || !inInbox(secDept, a) || inInbox(secOrg, a) {
		t.Fatalf("dopo il ricalcolo: %q, secdept %v, secorg %v", lv, inInbox(secDept, a), inInbox(secOrg, a))
	}

	// Il team passa sotto un altro reparto: il passo aperto resta a chi doveva firmare, finché non si ricalcola.
	admin.do("POST", "/api/v1/org/units/"+team+"/move", map[string]any{"parent_id": other}, http.StatusOK)
	stepB := stepOf(b)
	if !inInbox(secDept, b) || inInbox(secOrg, b) {
		t.Fatal("la riorganizzazione ha cambiato chi firmava il passo aperto")
	}
	admin.do("POST", "/api/v1/approvals/steps/"+stepB+"/recompute-signers", map[string]any{"reason": "Il team è passato ai sinistri"}, http.StatusNoContent)
	if lv, _ := level(stepB); lv != "org" || !inInbox(secOrg, b) || inInbox(secDept, b) {
		t.Fatalf("dopo lo spostamento e il ricalcolo: %q, secorg %v, secdept %v", lv, inInbox(secOrg, b), inInbox(secDept, b))
	}
	var logged int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from audit_log where action = 'approval.step.recompute_signers' and tenant_id = $1`, e.ten.TenantID).Scan(&logged); err != nil || logged != 2 {
		t.Fatalf("ricalcoli nel registro: %d (%v)", logged, err)
	}
}
