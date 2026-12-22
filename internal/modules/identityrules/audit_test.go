package identityrules

import (
	"encoding/json"
	"testing"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Il registro e le notifiche mantengono le chiavi di prima; la motivazione d'ufficio compare solo se c'è.
func TestAuditJSONContract(t *testing.T) {
	for _, c := range []struct {
		name string
		v    any
		want string
	}{
		{"move", moveAudit{MemberID: "m", From: "a", To: "b"}, `{"member_id":"m","from":"a","to":"b"}`},
		{"unit", unitMemberAudit{UnitID: "u", MemberID: "m"}, `{"unit_id":"u","member_id":"m"}`},
		{"place vuoto", placeAudit{From: "a"}, `{"from":"a","to":""}`},
		{"locate", locateAudit{}, `{"people":0}`},
		{"rule", ruleAudit{Rule: "r", RoleID: "ro", Scope: "org"}, `{"rule":"r","role_id":"ro","scope":"org"}`},
		{"grant senza unità", grantAudit{MemberID: "m", RoleID: "ro"}, `{"member_id":"m","role_id":"ro","unit_id":""}`},
		{"revoke", revokeAudit{UnitID: "u", Reason: "idp_rule_ended"}, `{"unit_id":"u","reason":"idp_rule_ended"}`},
		{"confirm", confirmNotice{Event: "assignment_confirm", Member: "Ada", MemberID: "m", FromUnit: "A", ToUnit: "B", Count: 2, At: "2026-01-31"},
			`{"event":"assignment_confirm","member":"Ada","member_id":"m","from_unit":"A","to_unit":"B","count":2,"at":"2026-01-31"}`},
		{"lapsed", lapsedNotice{Event: "assignment_lapsed", Member: "Ada", MemberID: "m", Role: "R", Unit: "U"},
			`{"event":"assignment_lapsed","member":"Ada","member_id":"m","role":"R","unit":"U"}`},
	} {
		if got := jsonOf(t, c.v); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
	p := &ruleAudit{Rule: "r", RoleID: "ro", Scope: "org"}
	p.setReason("motivo")
	if got := jsonOf(t, p); got != `{"by_admin_reason":"motivo","rule":"r","role_id":"ro","scope":"org"}` {
		t.Errorf("con motivazione: %s", got)
	}
}
