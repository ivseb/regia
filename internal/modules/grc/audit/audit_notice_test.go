package audit_test

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/grc/audit"
)

// Il contenuto delle notifiche deve restare quello che prima era una mappa: stesse chiavi,
// la scadenza vuota di una richiesta senza scadenza resta presente.
func TestAuditNoticeJSON(t *testing.T) {
	empty, due := "", "2026-01-31"
	cases := []struct {
		name string
		in   audit.AuditNotice
		want string
	}{
		{"richiesta senza scadenza", audit.AuditNotice{Event: "request_opened", Title: "T", Due: &empty, Request: "r1"},
			`{"event":"request_opened","title":"T","due":"","request":"r1"}`},
		{"richiesta con scadenza", audit.AuditNotice{Event: "request_opened", Title: "T", Due: &due, Request: "r1"},
			`{"event":"request_opened","title":"T","due":"2026-01-31","request":"r1"}`},
		{"commento", audit.AuditNotice{Event: "comment"}, `{"event":"comment"}`},
		{"rilievo", audit.AuditNotice{Event: "finding_opened", Title: "T", Severity: "high", Finding: "f1"},
			`{"event":"finding_opened","title":"T","severity":"high","finding":"f1"}`},
		{"risposta", audit.AuditNotice{Event: "request_answered", Title: "T", Request: "r1"}, `{"event":"request_answered","title":"T","request":"r1"}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
