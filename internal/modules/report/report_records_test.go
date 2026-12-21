package report

import (
	"encoding/json"
	"testing"
)

// Il JSON che finisce nel registro e negli avvisi deve restare quello delle vecchie mappe.
func TestReportRecordsJSON(t *testing.T) {
	day, red, none := "2026-01-02", "red", ""
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"avviso senza nota", updateRequestedPayload{Event: "update_requested"}, `{"event":"update_requested"}`},
		{"avviso con nota", updateRequestedPayload{Event: "update_requested", Quote: "ciao"}, `{"event":"update_requested","quote":"ciao"}`},
		{"registro senza destinatari", askUpdateAudit{Note: true}, `{"to":null,"note":true}`},
		{"promemoria", reminderPayload{Event: "due", Due: "2026-01-02"}, `{"event":"due","due":"2026-01-02"}`},
		{"impostazioni", settingsAudit{Frequency: "weekly", ReminderDays: 2, Phases: 3}, `{"frequency":"weekly","reminder_days":2,"phases":3,"regulatory":0}`},
		{"indicatore", indicatorAudit{Key: "k"}, `{"key":"k"}`},
		{"pacchetto", starterAudit{}, `{"added":0}`},
		{"creazione report", reportAudit{Element: "e", PeriodEnd: &day}, `{"element":"e","period_end":"2026-01-02"}`},
		{"eliminazione report", reportAudit{Element: "e"}, `{"element":"e"}`},
		{"invio report", reportAudit{Element: "e", PeriodEnd: &day, Overall: &red}, `{"element":"e","period_end":"2026-01-02","overall":"red"}`},
		{"invio report senza stato generale", reportAudit{Element: "e", PeriodEnd: &day, Overall: &none}, `{"element":"e","period_end":"2026-01-02","overall":""}`},
		{"periodicità senza valori", scheduleAudit{}, `{"frequency":null,"next_due":null}`},
		{"voce di storia", submittedActivity{Overall: "red", PeriodEnd: "2026-01-02", Report: "r"}, `{"overall":"red","period_end":"2026-01-02","report":"r"}`},
		{"avviso di invio", submittedPayload{Event: "submitted", Overall: "red", PeriodEnd: "2026-01-02"}, `{"event":"submitted","overall":"red","period_end":"2026-01-02"}`},
		{"pannello", panelChoice{Key: "rag", Visible: false}, `{"key":"rag","visible":false}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}
