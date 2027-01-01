package reorg

import (
	"encoding/json"
	"testing"
)

func TestPayloadContract(t *testing.T) {
	parent := "p1"
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"saved", savedPayload{Title: "t", EffectiveOn: "2026-01-01", Moves: 2}, `{"title":"t","effective_on":"2026-01-01","moves":2}`},
		{"scheduled", scheduledPayload{EffectiveOn: "2026-01-01"}, `{"effective_on":"2026-01-01"}`},
		{"moved", movedPayload{ParentID: &parent, ReorgID: "r"}, `{"parent_id":"p1","reorg_id":"r"}`},
		{"moved without parent", movedPayload{ReorgID: "r"}, `{"parent_id":null,"reorg_id":"r"}`},
		{"archived", reorgRefPayload{ReorgID: "r"}, `{"reorg_id":"r"}`},
		{"applied", appliedPayload{Moves: 3}, `{"moves":3}`},
		{"failed", failedPayload{Code: "c", Reason: "r"}, `{"code":"c","reason":"r"}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}

func TestReorgContract(t *testing.T) {
	got, err := json.Marshal(Reorg{ID: "r", Moves: []Move{{UnitID: "u"}}})
	want := `{"id":"r","title":"","note":"","effective_on":"","status":"","created_by":"","created_at":"0001-01-01T00:00:00Z","applied_at":null,"failure":null,"moves":[{"unit_id":"u","unit_name":"","new_parent_id":null,"new_parent_name":"","close":false}]}`
	if err != nil || string(got) != want {
		t.Errorf("%s (%v)", got, err)
	}
}
