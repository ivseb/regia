package sendback

import (
	"encoding/json"
	"testing"
)

// Storia, registro e notifiche mantengono le chiavi di prima; «by_admin» compare solo se la decisione è d'ufficio.
func TestPayloadsJSONContract(t *testing.T) {
	for _, c := range []struct {
		name string
		v    any
		want string
	}{
		{"ritorno", returnActivity{ReturnID: "r", Project: "P-1", Reason: "x"}, `{"return_id":"r","project":"P-1","reason":"x"}`},
		{"ritorno progetto", returnProjectActivity{ReturnID: "r", Request: "D-1", Reason: "x"}, `{"return_id":"r","request":"D-1","reason":"x"}`},
		{"registro", returnAudit{ReturnID: "r", ProjectID: "p", From: "A", To: "B", Alternatives: 2}, `{"return_id":"r","project_id":"p","from":"A","to":"B","alternatives":2}`},
		{"decisione", decisionPayload{ReturnID: "r", Decision: "close", Note: "n"}, `{"return_id":"r","decision":"close","note":"n"}`},
		{"decisione d'ufficio", decisionPayload{ReturnID: "r", Decision: "close", Note: "n", ByAdmin: true}, `{"return_id":"r","decision":"close","note":"n","by_admin":true}`},
		{"chiusura", closedActivity{Reason: "x", ReturnedCents: 5}, `{"reason":"x","returned_cents":5}`},
		{"registro chiusura", closeAudit{Reason: "x", ReturnCents: 5, BatchID: "b"}, `{"reason":"x","return_cents":5,"batch_id":"b"}`},
		{"impostazioni", settingsAudit{}, `{"return_phase":""}`},
		{"notifica", phaseNotice{From: "a", To: "b", ToCategory: "cancelled", Return: true}, `{"from":"a","to":"b","to_category":"cancelled","return":true}`},
	} {
		b, err := json.Marshal(c.v)
		if err != nil || string(b) != c.want {
			t.Errorf("%s: %s %v", c.name, b, err)
		}
	}
}
