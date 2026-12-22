package assignments

import (
	"encoding/json"
	"testing"

	"regia/internal/platform/separation"
)

// Il registro mantiene le chiavi di prima: avvisi e deroga compaiono solo se ci sono, «from» nullo resta null.
func TestAuditJSONContract(t *testing.T) {
	p := &assignAudit{UnitID: "u", RoleID: "r", MemberID: "m", Origin: "manual", Reason: "perché"}
	b, _ := json.Marshal(p)
	want := `{"unit_id":"u","role_id":"r","member_id":"m","group_id":"","holder_unit_id":"","origin":"manual","reason":"perché"}`
	if string(b) != want {
		t.Fatalf("base: %s", b)
	}
	p.SeparationWarnings = []separation.Warning{{Code: "incompatible_roles"}}
	p.SeparationOverride = "motivo"
	p.setReason("ufficio")
	b, _ = json.Marshal(p)
	want = `{"by_admin_reason":"ufficio","unit_id":"u","role_id":"r","member_id":"m","group_id":"","holder_unit_id":"","origin":"manual","reason":"perché","separation_warnings":[{"code":"incompatible_roles","params":null}],"separation_override":"motivo"}`
	if string(b) != want {
		t.Fatalf("completo: %s", b)
	}
	b, _ = json.Marshal(moveUnitAudit{To: "b", Reason: "r"})
	if string(b) != `{"from":null,"to":"b","reason":"r"}` {
		t.Fatalf("spostamento: %s", b)
	}
}
