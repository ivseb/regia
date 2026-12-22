package approval

import (
	"encoding/json"
	"testing"

	"regia/internal/platform/sqlval"
)

// Il JSON atteso è quello che producevano le mappe usate prima delle struct.
func TestDecisionPayloadsContract(t *testing.T) {
	by := "m1"
	amount := int64(1500)
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"decisione minima", decisionPayload{RequestID: "r", StepID: "s", Decision: "approved"}, `{"request_id":"r","step_id":"s","decision":"approved"}`},
		{"decisione completa", decisionPayload{RequestID: "r", StepID: "s", Decision: "approved_with_conditions", Conditions: 2, OnBehalfOf: &by, MeetingID: "mt", ByAdmin: true},
			`{"request_id":"r","step_id":"s","decision":"approved_with_conditions","conditions":2,"on_behalf_of":"m1","meeting_id":"mt","by_admin":true}`},
		{"storia decisione", decisionActivity{Decision: "rejected", Comment: "no"}, `{"decision":"rejected","comment":"no","conditions":""}`},
		{"apertura senza elemento", openPayload{Stage: "g"}, `{"element_id":null,"stage":"g","amount_cents":null}`},
		{"apertura con soggetto", openPayload{ElementID: sqlval.OptionalString("e"), Stage: "g", AmountCents: &amount, Subject: "budget"},
			`{"element_id":"e","stage":"g","amount_cents":1500,"subject":"budget"}`},
		{"firma", signaturePayload{RequestID: "r", StepID: "s", Decision: "approved", Signature: true, Left: 0}, `{"request_id":"r","step_id":"s","decision":"approved","signature":true,"left":0}`},
		{"livello senza unità", levelRef(signerLevel{Level: "org"}), `{"level":"org","unit_id":null}`},
		{"ritiro senza ritorno", withdrawnActivity{RequestID: "r", Stage: "g", Reason: "x"}, `{"request_id":"r","stage":"g","reason":"x"}`},
		{"correzione", reopenPayload{RequestID: "r", ElementID: "", Decision: "approved", RequestStatus: "pending", Reason: "x", ConditionsRemoved: 0},
			`{"request_id":"r","element_id":"","decision":"approved","request_status":"pending","reason":"x","back_to":"","conditions_removed":0}`},
		{"copertura parziale vuota", partialActivity{RequestID: "r", Comment: "n", Covered: []string{}, Remaining: []string{"a"}}, `{"request_id":"r","comment":"n","covered":[],"remaining":["a"]}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if string(b) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, b, c.want)
		}
	}
}

func TestStageStateContract(t *testing.T) {
	b, _ := json.Marshal(stageState{})
	if string(b) != `{"version":0}` {
		t.Errorf("senza politica: %s", b)
	}
	b, _ = json.Marshal(stageState{Version: 3, Rules: json.RawMessage(`{"rules":[]}`)})
	if string(b) != `{"version":3,"rules":{"rules":[]}}` {
		t.Errorf("con politica: %s", b)
	}
}
