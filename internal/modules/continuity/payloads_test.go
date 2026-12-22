package continuity

import (
	"encoding/json"
	"testing"
)

// Il contenuto del registro e delle risposte resta quello delle vecchie mappe.
func TestPayloadsKeepKeys(t *testing.T) {
	n := int32(30)
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"BIA avviata", biaCreateAudit{Capability: "CAP-1"}, `{"capability":"CAP-1"}`},
		{"BIA approvata", biaApproveAudit{Version: 2, RTO: &n}, `{"version":2,"rto_minutes":30,"rpo_minutes":null,"mtpd_minutes":null}`},
		{"test pianificato", testCreateAudit{Subject: "APP-1", Type: "restore"}, `{"subject":"APP-1","type":"restore"}`},
		{"esito del test", testOutcomeAudit{Outcome: "passed"}, `{"outcome":"passed","rto_measured_minutes":null,"rpo_measured_minutes":null}`},
		{"piano", planAudit{Target: "APP-1"}, `{"target":"APP-1"}`},
		{"configurazione", settingsAudit{Version: 3}, `{"version":3}`},
		{"elenco BIA", BIAListView{Items: []BIARow{}}, `{"items":[],"can":{"write":false,"approve":false,"admin":false}}`},
		{"mappa", GraphView{Nodes: map[string]GraphNode{}, Edges: []GraphEdge{}}, `{"nodes":{},"edges":[]}`},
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

func TestMinutesConversion(t *testing.T) {
	if intOf(nil) != nil || int32Of(nil) != nil {
		t.Fatal("nil resta nil")
	}
	v := 5256000
	if p := int32Of(&v); p == nil || *p != 5256000 {
		t.Fatalf("limite superiore: %v", p)
	}
	w := int32(7)
	if p := intOf(&w); p == nil || *p != 7 {
		t.Fatalf("lettura: %v", p)
	}
}
