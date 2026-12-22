package access

import (
	"encoding/json"
	"testing"
	"time"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// I valori attesi sono le mappe che il codice scriveva prima di avere le strutture: stesse chiavi, stessi null.
func TestAuditPayloadsKeepKeys(t *testing.T) {
	member := "m1"
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"create", campaignCreatedPayload{Kind: "regia"}, `{"kind":"regia"}`},
		{"delete", campaignDeletedPayload{Number: 3}, `{"number":3}`},
		{"decide", itemsDecidedPayload{Decision: "revoke", Items: 2, Outcomes: map[string]int{"applied": 2}}, `{"decision":"revoke","items":2,"outcomes":{"applied":2}}`},
		{"apply", itemsOutcomePayload{Items: 0, Outcomes: map[string]int{}}, `{"items":0,"outcomes":{}}`},
		{"reassign", itemsReassignedPayload{Items: 1, Reviewer: "r"}, `{"items":1,"reviewer":"r"}`},
		{"launch", campaignLaunchedPayload{Items: 5, Reviewers: 2}, `{"items":5,"reviewers":2}`},
		{"close", campaignClosedPayload{AutoDecided: 1, Undecided: "keep", Outcomes: map[string]int{}}, `{"auto_decided":1,"outcomes":{},"undecided":"keep"}`},
		{"unit revoke nulls", unitAssignmentRevokedPayload{Reason: "r", Via: "access_review", Item: "i"},
			`{"unit_id":null,"element_id":null,"reason":"r","via":"access_review","item":"i"}`},
		{"import", accountsImportedPayload{Import: "i", Source: "csv", Mode: "full", Counts: ImportCounts{Added: 1, Total: 1}},
			`{"import":"i","source":"csv","mode":"full","counts":{"added":1,"removed":0,"changed":0,"unchanged":0,"unmatched":0,"verified":0,"total":1}}`},
		{"expired role nulls", accessExpiredRolePayload{Assignment: "a", Member: &member}, `{"assignment":"a","member":"m1","group":null}`},
		{"expired group", accessExpiredGroupPayload{Member: "m"}, `{"member":"m"}`},
	}
	for _, c := range cases {
		var got, want any
		if err := json.Unmarshal([]byte(jsonOf(t, c.v)), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(c.want), &want); err != nil {
			t.Fatal(err)
		}
		if jsonOf(t, got) != jsonOf(t, want) {
			t.Errorf("%s: %s, atteso %s", c.name, jsonOf(t, c.v), c.want)
		}
	}
}

func TestNoticesOmitOptionalKeys(t *testing.T) {
	due := "2026-01-31"
	if got := jsonOf(t, campaignNotice{Event: "review_assigned", CampaignID: "c", Number: 4, Title: "T", Count: 2}); got !=
		`{"event":"review_assigned","campaign_id":"c","number":4,"title":"T","count":2}` {
		t.Errorf("senza scadenza: %s", got)
	}
	if got := jsonOf(t, campaignNotice{Event: "review_reminder", CampaignID: "c", Number: 4, Title: "T", Count: 2, Due: &due}); got !=
		`{"event":"review_reminder","campaign_id":"c","number":4,"title":"T","count":2,"due":"2026-01-31"}` {
		t.Errorf("con scadenza: %s", got)
	}
	id := "m1"
	if got := jsonOf(t, roleExpiredNotice{Event: "expired", What: "role", Member: "Ada", Role: "R"}); got !=
		`{"event":"expired","what":"role","member":"Ada","role":"R"}` {
		t.Errorf("ruolo di un gruppo: %s", got)
	}
	if got := jsonOf(t, roleExpiredNotice{Event: "expired", What: "role", Member: "Ada", Role: "R", MemberID: &id}); got !=
		`{"event":"expired","what":"role","member":"Ada","role":"R","member_id":"m1"}` {
		t.Errorf("ruolo di una persona: %s", got)
	}
	if got := jsonOf(t, expirySoonNotice{Event: "expiry_soon", What: "member", Member: "Ada", MemberID: "m1", At: "2026-01-02"}); got !=
		`{"event":"expiry_soon","what":"member","member":"Ada","member_id":"m1","role":"","group":"","at":"2026-01-02"}` {
		t.Errorf("scadenza vicina: %s", got)
	}
}

func TestSnapshotsKeepKeysAndNulls(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"role", roleSnapshot{Email: "a@x", MemberType: "internal", Origin: "local", Status: "active", Dormant: true, Permissions: []string{}},
			`{"email":"a@x","member_type":"internal","origin":"local","status":"active","last_login_at":null,"dormant":true,"permissions":[],"admin":false,"expires_at":null}`},
		{"group", groupSnapshot{Email: "a@x", LastLoginAt: &at, Roles: []string{"R"}},
			`{"email":"a@x","member_type":"","origin":"","status":"","last_login_at":"2026-01-02T03:04:05Z","dormant":false,"idp_managed":false,"roles":["R"],"expires_at":null}`},
		{"group role", groupRoleSnapshot{Permissions: []string{"*"}, Admin: true, Members: 3},
			`{"permissions":["*"],"admin":true,"system_group":false,"members":3,"idp_managed":false,"expires_at":null}`},
		{"membership", membershipSnapshot{StakeholderRoles: 2},
			`{"email":"","member_type":"","origin":"","status":"","last_login_at":null,"dormant":false,"access_until":null,"stakeholder_roles":2}`},
		{"app role", appRoleSnapshot{AccountKey: "k", MemberStatus: "none", Roles: []string{}},
			`{"account_key":"k","email":"","display_name":"","privileged":false,"last_login_at":null,"dormant":false,"member_status":"none","member_name":null,"application_key":"","application":"","roles":[]}`},
		{"unit assignment", unitAssignmentSnapshot{Scope: "unit", HolderKind: "member", Permissions: []string{}},
			`{"scope":"unit","holder_kind":"member","unit_id":null,"element_id":null,"origin":"","reason":"","expires_at":null,"permissions":[],"admin":false}`},
	}
	for _, c := range cases {
		if got := jsonOf(t, c.v); got != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
