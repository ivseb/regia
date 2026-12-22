//go:build devtools

// Aiuti per le prove di approvazioni, firme e controlli di passaggio.

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/governance"
	"regia/internal/platform/db"
)

func passoAttivo(t *testing.T, u *user, key string) map[string]any {
	t.Helper()
	for _, a := range u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"].([]any) {
		for _, s := range a.(map[string]any)["steps"].([]any) {
			if m := s.(map[string]any); m["decision"] == "pending" && (m["can_decide"] == true || m["not_you"] != nil) {
				return m
			}
		}
	}
	t.Fatalf("nessun passo attivo su %s", key)
	return nil
}

// stepRole e passoOrgano sono i passi di una politica scritta dai test.
func stepRole(role string) map[string]any {
	return map[string]any{"approvers": []any{map[string]any{"role": role}}}
}

// catenaSeparata porta l'organizzazione a «Separatamente» (due approvazioni distinte): per le prove che
// guardano l'approvazione della richiesta dopo un budget approvato dalla sua catena. Le organizzazioni nuove
// partono da «Insieme».
func catenaSeparata(t *testing.T, e *ondataEnv) {
	t.Helper()
	if _, err := e.d.Owner.Exec(context.Background(), `update finance_settings set approval_mode = 'separate' where tenant_id = $1`, e.tenantID); err != nil {
		t.Fatal(err)
	}
}

// gateOf cerca un controllo del passaggio verso «to» nel dettaglio dell'elemento.
func gateOf(t *testing.T, u *user, key, to, gate string) map[string]any {
	t.Helper()
	for _, tr := range u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["transitions"].([]any) {
		m := tr.(map[string]any)
		if m["to"] != to {
			continue
		}
		for _, g := range m["gates"].([]any) {
			if gm := g.(map[string]any); gm["key"] == gate {
				return gm
			}
		}
	}
	return nil
}

// signerScene prepara un ambiente «Da fare» in cui l'approvazione chiede il ruolo «Security», assegnabile
// sull'organizzazione e sulle unità, e un albero direzione → reparto → team con il team responsabile.
type signerScene struct {
	e                    *todoEnv
	roleID               string
	division, dept, team string
}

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

func ratifyList(t *testing.T, d *db.DB, tenantID, bodyID string) []governance.RatifyItem {
	t.Helper()
	var out []governance.RatifyItem
	if err := d.InTenant(context.Background(), tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = governance.OffSessionToRatify(context.Background(), tx, bodyID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}
