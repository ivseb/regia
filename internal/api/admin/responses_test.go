package admin

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func sameJSON(t *testing.T, got any, want string) {
	t.Helper()
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var g, w any
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("JSON %s, atteso %s", b, want)
	}
}

func TestResponseContracts(t *testing.T) {
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	sameJSON(t, createdID{ID: "x"}, `{"id":"x"}`)
	sameJSON(t, LinkJSON{Kind: "invite", Path: "/invite/t", ExpiresAt: at}, `{"kind":"invite","path":"/invite/t","expires_at":"2030-01-02T03:04:05Z"}`)
	sameJSON(t, LinkJSON{Kind: "invite", Path: "/invite/t", ExpiresAt: at, URL: "https://x/invite/t"},
		`{"kind":"invite","path":"/invite/t","expires_at":"2030-01-02T03:04:05Z","url":"https://x/invite/t"}`)
	sameJSON(t, memberCreatedResponse{MemberID: "m"}, `{"member_id":"m","new_account":false,"link":null,"emailed":false}`)
	sameJSON(t, linkResponse{}, `{"link":null,"emailed":false}`)
	sameJSON(t, assignedResponse{ID: "a", Warnings: nil}, `{"id":"a","warnings":null}`)
	sameJSON(t, idpResponse{}, `{"settings":{"provisioning":false,"allowed_domains":null,"groups_claim":"","groups_separator":"","groups_unreadable_at":null,"department_claim":"","updated_at":null},
		"groups":null,"scim_tokens":null,"scim_active":false,"scim_base_url":"","oidc":{"enabled":false,"name":""},"all_members_roles":null,"only_viewer":0}`)
	sameJSON(t, securityResponse{}, `{"security":null,"sessions_closed":0}`)
	sameJSON(t, membersResponse{}, `{"items":null,"more":false,"me":"","sso_only":false,"email_available":false}`)
}
