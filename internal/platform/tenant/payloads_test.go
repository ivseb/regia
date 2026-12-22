package tenant

import (
	"encoding/json"
	"testing"
)

// Il registro riceve le stesse chiavi che scrivevano le mappe; le liste nulle restano null.
func TestAuditPayloadsKeepJSONContract(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  string
	}{
		{"creazione", createPayload{Slug: "acme", BaseCurrency: "EUR"}, `{"slug":"acme","base_currency":"EUR","first_instance":false}`},
		{"membro con liste nulle", memberAddPayload{MemberType: "standard"}, `{"roles":null,"groups":null,"member_type":"standard"}`},
		{"membro con liste", memberAddPayload{Roles: []string{"editor"}, Groups: []string{}, MemberType: "supplier"}, `{"roles":["editor"],"groups":[],"member_type":"supplier"}`},
		{"nome", renamePayload{Field: "name"}, `{"field":"name"}`},
		{"stato", statusPayload{From: "active", To: "suspended"}, `{"from":"active","to":"suspended"}`},
		{"ingresso del superamministratore", platformAdminJoinPayload{ByAdmin: true, PlatformAdmin: true, Changes: []string{"member"}},
			`{"by_admin":true,"platform_admin":true,"changes":["member"]}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.value)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
