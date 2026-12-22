package sectest

import (
	"encoding/json"
	"testing"
)

// Il contenuto del registro, delle attività e degli avvisi resta quello delle vecchie mappe.
func TestPayloadsKeepKeys(t *testing.T) {
	yes, removed := true, "voce"
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"voce spuntata", checklistAudit{Ordinal: 2, Done: &yes}, `{"ordinal":2,"done":true}`},
		{"voce tolta", checklistAudit{Ordinal: 2, Removed: &removed}, `{"ordinal":2,"removed":"voce"}`},
		{"attività: spunta tolta", checklistActivity{Ordinal: 1, Done: new(bool)}, `{"ordinal":1,"done":false}`},
		{"attività: voce tolta", checklistActivity{Ordinal: 1, Removed: &yes}, `{"ordinal":1,"removed":true}`},
		{"rilievi", findingsAudit{Count: 2, Findings: []string{"a", "b"}}, `{"count":2,"findings":["a","b"]}`},
		{"attività rilievi", findingsActivity{Count: 2}, `{"count":2}`},
		{"richiesta", createAudit{Kind: "pentest", Applications: []string{"a"}}, `{"kind":"pentest","applications":["a"],"project":""}`},
		{"modifica", updateActivity{Kind: "dast"}, `{"kind":"dast"}`},
		{"avviso di scadenza", cadenceNotice{Event: "sectest_due_pentest", Kind: "pentest", Due: "2026-01-01"}, `{"event":"sectest_due_pentest","kind":"pentest","due":"2026-01-01"}`},
		{"ultimo test", LastTest{Key: "K", ConcludedAt: "2026-01-01"}, `{"key":"K","concluded_at":"2026-01-01","outcome":""}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, b, c.want)
		}
	}
}

// Una scadenza senza test fatti mostra gli stessi null di prima.
func TestDueItemNeverDoneJSON(t *testing.T) {
	b, err := json.Marshal(DueItem{Status: DueNever})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"application":{"id":"","key":"","title":""},"criticality":"","kind":"","months":0,"last_test":null,"due_on":null,"days_left":null,"status":"never_done","booked":null}`
	if string(b) != want {
		t.Errorf("%s, atteso %s", b, want)
	}
}

func TestChecklistOrdinalRange(t *testing.T) {
	if _, err := checklistOrdinal(4294967297); err == nil {
		t.Error("un numero fuori dall'intervallo deve essere rifiutato")
	}
	if n, err := checklistOrdinal(7); err != nil || n != 7 {
		t.Errorf("7: %d, %v", n, err)
	}
}
