package suppliers

import (
	"encoding/json"
	"testing"
	"time"
)

// Le righe lette dal database mantengono le chiavi e i null delle vecchie risposte.
func TestRowsKeepJSONContract(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"fornitore senza fine", Row{ID: "s", Name: "N", CreatedAt: at}, `{"id":"s","name":"N","note":"","archived":false,"created_at":"2026-01-02T03:04:05Z","people":0,"active_applications":0,"next_end":null}`},
		{"affidamento revocato", Assignment{ID: "a", State: "revoked", CreatedAt: at}, `{"id":"a","supplier_id":"","supplier":"","application_id":"","application_key":"","application":"","starts_on":"","ends_on":"","note":"","granted_by":null,"created_at":"2026-01-02T03:04:05Z","revoked_at":null,"revoked_by":null,"revoke_note":"","state":"revoked"}`},
		{"applicazione del portale", PortalApp{ID: "p"}, `{"id":"p","key":"","title":"","criticality":null,"team":null,"ends_on":"","critical":0,"high":0,"medium":0,"low":0,"overdue":0,"next_due":null}`},
		{"incarico interno", InternalWork{OtherID: "x"}, `{"id":"","scope":"","materials":"","expires_at":"0001-01-01T00:00:00Z","taken_at":null,"submitted_at":null,"report":"","person":"","change":"","test":"","approved_at":null,"revoked_at":null,"approver":"","active":false}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s:\n%s\natteso\n%s", c.name, b, c.want)
		}
	}
}
