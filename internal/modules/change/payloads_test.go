package change

import (
	"encoding/json"
	"testing"
)

func TestPayloadJSONContract(t *testing.T) {
	cases := map[string]struct {
		in   any
		want string
	}{
		"release":      {releaseOrigin{Service: "s", Version: "1", Environment: "e", Change: "CHG-1"}, `{"service":"s","version":"1","environment":"e","change":"CHG-1"}`},
		"create":       {changeCreateAudit{Number: "CHG-1", Aliases: []string{}, Element: "CHG-1"}, `{"number":"CHG-1","aliases":[],"element":"CHG-1"}`},
		"items":        {itemsAudit{Items: 2}, `{"items":2}`},
		"settings":     {settingsAudit{Verifications: 3}, `{"verifications":3}`},
		"applications": {applicationsAudit{Added: 1, Removed: 0, Change: "CHG-1"}, `{"added":1,"removed":0,"change":"CHG-1"}`},
		"scope":        {scopeReviewAudit{Revision: 2, Reason: "r", ByAdmin: true, Stamp: "x"}, `{"revision":2,"reason":"r","by_admin":true,"stamp":"x"}`},
		"verification": {Verification{ID: "1"}, `{"id":"1","ordinal":0,"item":"","outcome":"","note":"","by":null,"at":null}`},
	}
	for name, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", name, got, err, c.want)
		}
	}
}

func TestScopeTargetsDecode(t *testing.T) {
	var r ScopeRevision
	if err := json.Unmarshal([]byte(`{"revision":1,"submitted_at":"2026-01-02T03:04:05Z","targets":[]}`), &r); err != nil || r.Targets == nil {
		t.Fatalf("targets vuoti: %v %v", r.Targets, err)
	}
}
