package emergency

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPayloadJSONContract(t *testing.T) {
	ends := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	unit := "u1"
	cases := map[string]struct {
		in   any
		want string
	}{
		"settings":      {settingsAudit{Enabled: true}, `{"enabled":true,"from":false}`},
		"role":          {roleAudit{Emergency: true}, `{"emergency":true}`},
		"reviewDue":     {reviewDueAudit{Reviewers: 2}, `{"reviewers":2}`},
		"review":        {reviewAudit{Outcome: "justified", MemberID: "m"}, `{"outcome":"justified","member_id":"m"}`},
		"request":       {requestAudit{Role: "r", UnitID: &unit, Hours: 2, Reason: "x", EndsAt: ends}, `{"role":"r","unit_id":"u1","element_id":null,"hours":2,"reason":"x","ends_at":"2026-01-02T03:04:05Z"}`},
		"reviewDueNote": {reviewDueNotice{Event: "e", Member: "m", Target: "t", AccessID: "a"}, `{"event":"e","member":"m","target":"t","access_id":"a"}`},
		"requestNotice": {requestNotice{Event: "e", Member: "m", Target: "t", Hours: 1, Until: "u", AccessID: "a"}, `{"event":"e","member":"m","target":"t","hours":1,"until":"u","access_id":"a"}`},
		"access":        {Access{ID: "1"}, `{"id":"1","member_id":"","member_name":"","role_name":"","unit_id":null,"element_id":null,"target":"","reason":"","starts_at":"0001-01-01T00:00:00Z","ends_at":"0001-01-01T00:00:00Z","active":false,"review_status":"","review_outcome":null,"review_note":"","reviewed_by":null,"reviewed_at":null,"can_review":false}`},
	}
	for name, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", name, got, err, c.want)
		}
	}
}
