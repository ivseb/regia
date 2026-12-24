package platform

import (
	"encoding/json"
	"testing"
)

// Le stringhe attese sono quelle che producevano le mappe sostituite (chiavi in ordine alfabetico).
func TestResponsesJSONContract(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"elenco nullo", itemsOut{}, `{"deleted":null,"items":null}`},
		{"nome", renamedOut{ID: "i", Name: "n"}, `{"id":"i","name":"n"}`},
		{"stato", statusOut{ID: "i", Status: "active"}, `{"id":"i","status":"active"}`},
		{"creata", createdOut{TenantID: "t", Slug: "s", Name: "n"}, `{"name":"n","slug":"s","tenant_id":"t"}`},
		{"invito fallito", createdOut{TenantID: "t", Slug: "s", Name: "n", InviteError: true}, `{"invite_error":true,"name":"n","slug":"s","tenant_id":"t"}`},
		{"invito", createdOut{TenantID: "t", Slug: "s", Name: "n", Invite: &inviteOut{Email: "e"}},
			`{"invite":{"email":"e","emailed":false,"link":null},"name":"n","slug":"s","tenant_id":"t"}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, b, c.want)
		}
	}
}
