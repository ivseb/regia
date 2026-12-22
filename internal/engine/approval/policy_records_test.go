package approval

import (
	"encoding/json"
	"reflect"
	"testing"
)

// jsonEqual confronta due valori dopo la codifica: l'ordine delle chiavi non conta (il registro è jsonb).
func jsonEqual(t *testing.T, got, want any) {
	t.Helper()
	var g, w any
	for _, p := range []struct {
		in  any
		out *any
	}{{got, &g}, {want, &w}} {
		b, err := json.Marshal(p.in)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, p.out); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("json diverso:\n  nuovo   %v\n  vecchio %v", g, w)
	}
}

func TestReassignAuditKeepsNulls(t *testing.T) {
	role := "approver"
	got := reassignAudit{RequestID: "r1", ElementID: nil, Reason: "assente", Active: true,
		Before: reassignBefore{Approver: "Anna", RoleKey: &role},
		After:  reassignAfter{Approver: "Luca", MemberID: "m2"}}
	want := map[string]any{"request_id": "r1", "element_id": nil, "reason": "assente", "active": true,
		"before": map[string]any{"approver": "Anna", "member_id": (*string)(nil), "body_id": (*string)(nil), "role_key": &role, "pool": false},
		"after":  map[string]any{"approver": "Luca", "member_id": "m2"}}
	jsonEqual(t, got, want)
}

func TestPolicyAuditShapes(t *testing.T) {
	rules := Policy{}
	jsonEqual(t, policyCreateAudit{Stage: "@risk_acceptance", Version: 1, After: &policyRulesAudit{"Rischi", rules}},
		map[string]any{"stage": "@risk_acceptance", "version": 1, "before": nil, "after": map[string]any{"name": "Rischi", "rules": rules}})
	jsonEqual(t, policyUpdateAudit{Stage: "s", Type: "", VersionBefore: 2, Version: 3,
		Before: &policyRulesAudit{"N", rules}, After: &policyRulesAudit{"N", rules}},
		map[string]any{"stage": "s", "type": "", "version_before": 2, "version": 3,
			"before": map[string]any{"name": "N", "rules": rules}, "after": map[string]any{"name": "N", "rules": rules}})
}

func TestDelegationRevokeAuditFlat(t *testing.T) {
	got := delegationRevokeAudit{delegationAudit: delegationAudit{"a", "b", "all", "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z", "2026-01-01", "2026-01-02"}, Was: "future"}
	want := map[string]any{"from_member_id": "a", "to_member_id": "b", "scope": "all", "was": "future",
		"valid_from": "2026-01-01T00:00:00Z", "valid_to": "2026-01-02T00:00:00Z", "from_date": "2026-01-01", "to_date": "2026-01-02"}
	jsonEqual(t, got, want)
}

func TestNoticePayloads(t *testing.T) {
	jsonEqual(t, escalationNotice{"escalation", "r", "s", "01/01/2026", "Anna"},
		map[string]any{"event": "escalation", "request_id": "r", "stage": "s", "due": "01/01/2026", "waiting": "Anna"})
	jsonEqual(t, reassignNotice{"r", "s", true}, map[string]any{"request_id": "r", "stage": "s", "reassigned": true})
	jsonEqual(t, conditionActivity{"r", "testo", ""}, map[string]any{"request_id": "r", "condition": "testo", "note": ""})
}
