package changemodel

import (
	"encoding/json"
	"testing"
)

func TestPayloadJSONContract(t *testing.T) {
	cases := map[string]struct {
		in   any
		want string
	}{
		"key":        {modelKeyAudit{Key: "MCS-1"}, `{"key":"MCS-1"}`},
		"proposed":   {revokeProposedAudit{Key: "MCS-1"}, `{"key":"MCS-1","incident_id":""}`},
		"meeting":    {meetingAudit{MeetingID: "m"}, `{"meeting_id":"m"}`},
		"activity":   {revokeProposedActivity{Reason: "r"}, `{"reason":"r","incident":""}`},
		"dismissed":  {revokeDismissedActivity{Note: "n", MeetingID: "m"}, `{"note":"n","meeting_id":"m"}`},
		"definition": {Definition{Condition: "x"}, `{"condition":"x","window":null,"valid_until":null,"sample_rate":0,"revoke_proposed_at":null,"revoke_reason":null,"revoke_incident_id":null,"revoke_proposed_by":null}`},
	}
	for name, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", name, got, err, c.want)
		}
	}
}
