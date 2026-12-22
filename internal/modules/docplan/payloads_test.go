package docplan

import (
	"encoding/json"
	"testing"
)

// Il contenuto del registro, delle attività e degli avvisi resta quello delle vecchie mappe.
func TestPayloadsKeepKeys(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"configurazione", configAudit{Rows: 3, ArchivedMissing: 1}, `{"rows":3,"archived_missing":1}`},
		{"configurazione ripristinata", configAudit{Rows: 3, RestoredFromVersion: 2}, `{"rows":3,"archived_missing":0,"restored_from_version":2}`},
		{"cambio autore: attività", authorActivity{Document: "Piano", Author: "Anna"}, `{"document":"Piano","author":"Anna"}`},
		{"cambio autore: registro", authorAudit{MemberID: "m"}, `{"member_id":"m","group_id":""}`},
		{"sollecito", nudgeNotice{Event: "doc_nudge", Document: "D", Project: "P-1", ProjectTitle: "T"}, `{"event":"doc_nudge","document":"D","project":"P-1","project_title":"T"}`},
		{"non più richiesto", notRequiredActivity{Row: "r", Deliverable: "d"}, `{"row":"r","deliverable":"d"}`},
		{"richiesto", requiredActivity{Document: "D", Deliverable: "DEL-1", Page: "KB-1"}, `{"document":"D","deliverable":"DEL-1","page":"KB-1"}`},
		{"richiesto di nuovo", requiredAgainActivity{Document: "D", Deliverable: "d"}, `{"document":"D","deliverable":"d"}`},
		{"documento richiesto: registro", requiredAudit{Project: "P-1", Row: "r", Page: "KB-1", Approver: true}, `{"project":"P-1","row":"r","page":"KB-1","approver":true}`},
		{"ricalcolo", recalcAudit{Created: 1}, `{"created":1,"cancelled":0,"reactivated":0}`},
		{"completato: attività", completeActivity{Document: "D", Version: 2}, `{"document":"D","version":2}`},
		{"completato: registro", completeAudit{Version: 2}, `{"version":2}`},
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
