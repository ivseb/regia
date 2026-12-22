package timesheet

import (
	"encoding/json"
	"testing"
)

// Le voci di storia e di registro mantengono le chiavi e l'assenza di chiavi opzionali di prima.
func TestTimeRecordsJSON(t *testing.T) {
	asked := ""
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"cella", cellActivity{Minutes: 90, Date: "2026-01-05", Timesheet: true}, `{"minutes":90,"date":"2026-01-05","timesheet":true}`},
		{"riapertura senza dettagli", reopenAudit{Week: "2026-01-05"}, `{"week":"2026-01-05"}`},
		{"riapertura con richiesta vuota", reopenAudit{Week: "2026-01-05", Reason: "x", Request: &asked}, `{"week":"2026-01-05","reason":"x","request":""}`},
		{"impostazioni senza blocco", timeSettingsAudit{RequireApproval: true, ApproverMode: "admin"}, `{"require_approval":true,"approver_mode":"admin","locked_until":null}`},
		{"esito", decisionAudit{Week: "2026-01-05"}, `{"week":"2026-01-05","comment":""}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}
