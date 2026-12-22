package admin

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"regia/internal/platform/separation"
)

// sameJSON confronta il JSON prodotto con quello che producevano le vecchie mappe.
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

func TestAuditPayloadContracts(t *testing.T) {
	user := "u1"
	at := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	sameJSON(t, suspendPayload{Source: "admin", TokensRevoked: 2, SessionsClosed: 1, From: "active"},
		`{"source":"admin","tokens_revoked":2,"sessions_closed":1,"from":"active"}`)
	sameJSON(t, roleAssignedPayload{Assignment: "a"}, `{"assignment":"a","member":null,"group":null,"expires_at":null}`)
	sameJSON(t, roleAssignedPayload{Assignment: "a", Member: &user, ExpiresAt: &at, SeparationOverride: "motivo",
		SeparationWarnings: []separation.Warning{{Code: "incompatible_roles"}}},
		`{"assignment":"a","member":"u1","group":null,"expires_at":"2030-01-02T03:04:05Z","separation_override":"motivo","separation_warnings":[{"code":"incompatible_roles","params":null}]}`)
	sameJSON(t, memberCreatedPayload{MemberType: "standard", Roles: []string{}, Groups: []string{"g"}, Account: "acc"},
		`{"member_type":"standard","roles":[],"groups":["g"],"new_account":false,"account":"acc","access_until":null,"supplier":""}`)
	sameJSON(t, memberUpdatedPayload{DisplayName: true, MemberType: &typeChange{From: "standard", To: "requester"}},
		`{"display_name":true,"member_type":{"from":"standard","to":"requester"}}`)
	sameJSON(t, memberUpdatedPayload{}, `{}`)
	sameJSON(t, invitationAcceptedPayload{NewAccount: true}, `{"new_account":true}`)
	sameJSON(t, invitationAcceptedPayload{NewAccount: true, PasswordSet: true}, `{"new_account":true,"password_set":true}`)
	sameJSON(t, assignmentExpiryPayload{Assignment: "a", Group: &user}, `{"assignment":"a","member":null,"group":"u1","expires_at":null}`)
	sameJSON(t, memberExpiryPayload{}, `{"access_until":null}`)
	sameJSON(t, groupRenamedPayload{Renamed: true}, `{"renamed":true}`)
	sameJSON(t, roleCreatedPayload{Permissions: []string{"a"}}, `{"permissions":["a"]}`)
	sameJSON(t, roleCreatedPayload{Permissions: []string{"a"}, CopyOf: "r"}, `{"permissions":["a"],"copy_of":"r"}`)
	sameJSON(t, idpSyncPayload{Source: "oidc", GroupsAdded: []string{}, GroupsRemoved: []string{"g"}},
		`{"source":"oidc","groups_added":[],"groups_removed":["g"]}`)
	sameJSON(t, reactivatedPayload{}, `{"source":null}`)
	sameJSON(t, scimGroupPayload{MembersAdded: 1}, `{"members_added":1,"members_removed":0}`)
}

func TestWithExtraKeepsPayloadAndOverrides(t *testing.T) {
	got, err := withExtra(unassignedPayload{Assignment: "a"}, map[string]any{"campaign": "c", "assignment": "b"})
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, `{"assignment":"b","member":null,"group":null,"campaign":"c"}`)
	got, err = withExtra(nil, map[string]any{"scim_token": "t"})
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, `{"scim_token":"t"}`)
}

func TestNewMemberJSON(t *testing.T) {
	m := newMember(memberFields{ID: "m", Roles: []byte(`[{"id":"r","name":"Lettore","key":"viewer","assignment_id":"a","via_group":null,"admin":false,"expires_at":null}]`),
		Groups: []byte(`[]`), Units: []byte(`[]`)})
	if !m.OnlyViewer || m.Admin {
		t.Errorf("OnlyViewer %v Admin %v", m.OnlyViewer, m.Admin)
	}
	b, _ := json.Marshal(m)
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"last_login_at", "invite_expires_at", "access_until", "suspended_source"} {
		if v, ok := got[k]; !ok || v != nil {
			t.Errorf("%s = %v, atteso null", k, v)
		}
	}
	if g, ok := got["groups"].([]any); !ok || len(g) != 0 {
		t.Errorf("groups = %v, atteso []", got["groups"])
	}
}

func TestOptionalTrim(t *testing.T) {
	if optionalTrim("  ") != nil || optionalTrim("") != nil {
		t.Error("vuoto o spazi devono diventare NULL")
	}
	if p := optionalTrim(" x "); p == nil || *p != " x " {
		t.Error("il valore resta com'è")
	}
}
