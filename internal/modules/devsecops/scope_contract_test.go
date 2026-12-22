package devsecops

import (
	"encoding/json"
	"testing"
	"time"
)

// Il JSON delle risposte e degli eventi di registro dei rilasci deve restare quello delle vecchie mappe.
func TestReleasePayloadContract(t *testing.T) {
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"bacheca vuota", ScopeBoardOut{Plans: []ScopeCard{}, Manage: true}, `{"plans":[],"manage":true}`},
		{"rilascio dell'asset senza data", AssetReleaseSaveAudit{Asset: "a", Change: "CHG1", Environment: "prod", Items: 2},
			`{"asset":"a","change":"CHG1","environment":"prod","planned_for":null,"items":2,"excluded":0}`},
		{"certificazione", CertificationAudit{Change: "CHG1", Version: 3, SHA256: "ab", Releases: 1, Items: 4},
			`{"change":"CHG1","version":3,"sha256":"ab","releases":1,"items":4}`},
		{"registrazione a mano", ReleaseManualAudit{Plan: "p", Service: "s", Version: "1.0", Environment: "prod", Change: "CHG1", At: at, Reason: "r", Gate: "pass", Decision: "d", Created: true},
			`{"plan":"p","service":"s","version":"1.0","environment":"prod","change":"CHG1","at":"2026-03-01T10:00:00Z","reason":"r","gate":"pass","decision":"d","by_admin":false,"created":true}`},
		{"annullo", ReleaseVoidAudit{Version: "1.0", Environment: "prod"}, `{"plan":"","version":"1.0","environment":"prod","change":"","reason":""}`},
	}
	for _, c := range cases {
		raw, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, raw, c.want)
		}
	}
}
