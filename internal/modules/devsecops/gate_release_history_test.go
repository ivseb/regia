package devsecops

import (
	"encoding/json"
	"testing"
)

func TestReleaseOutcomeForecastAndHistory(t *testing.T) {
	oggi := &GateOutcome{RawResult: "fail", Mode: "warn"}
	for _, tt := range []struct {
		name      string
		installed bool
		recorded  *GateRecorded
		want      string
	}{
		{"avviso sul piano", false, nil, AcceptedWarn},
		{"installata senza decisione", true, nil, AcceptedNoDecision},
		{"installata dopo esito positivo", true, &GateRecorded{Outcome: "pass"}, ""},
		{"avviso registrato", true, &GateRecorded{Outcome: "warn"}, ""},
		{"esito negativo registrato", true, &GateRecorded{Outcome: "fail"}, AcceptedIgnored},
		{"deroga storica", true, &GateRecorded{Outcome: "fail", Overridden: true}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if a := AcceptedBy(oggi, tt.installed, tt.recorded); a != nil {
				got = a.How
			}
			if got != tt.want {
				t.Fatalf("ottenuto %q, atteso %q", got, tt.want)
			}
		})
	}
}

// Le chiavi dei dati della storia e del registro sono lette altrove: restano quelle delle vecchie mappe.
func TestGatePayloadsKeepKeys(t *testing.T) {
	for _, tt := range []struct {
		name string
		got  any
		want string
	}{
		{"decisione senza deroga", GateDecisionActivity{Environment: "prod", Result: "fail", RawResult: "fail", Version: "1.0", Decision: "d1", Mode: "block"},
			`{"environment":"prod","result":"fail","raw_result":"fail","version":"1.0","decision":"d1","mode":"block"}`},
		{"decisione con deroga", GateDecisionActivity{Environment: "prod", Result: "pass", RawResult: "fail", Version: "", Decision: "d1", Mode: "block", Override: "o1"},
			`{"environment":"prod","result":"pass","raw_result":"fail","version":"","decision":"d1","mode":"block","override":"o1"}`},
		{"registro della decisione", GateDecisionAudit{Application: "a", Environment: "prod", Result: "pass", RawResult: "pass", Mode: "warn", Reasons: 2},
			`{"application":"a","request":"","environment":"prod","version":"","commit":"","change":"","result":"pass","raw_result":"pass","mode":"warn","overridden":false,"reasons":2}`},
		{"richiesta di deroga", GateOverrideRequestAudit{Application: "a", Environment: "prod", Decision: "d", Hours: 24, Approval: "r"},
			`{"application":"a","environment":"prod","decision":"d","hours":24,"approval":"r"}`},
		{"politica", GatePolicyAudit{Environment: "prod", Mode: "block", Rules: 0, Override: true}, `{"environment":"prod","mode":"block","rules":0,"override":true}`},
	} {
		b, err := json.Marshal(tt.got)
		if err != nil || string(b) != tt.want {
			t.Errorf("%s: %s (%v), atteso %s", tt.name, b, err, tt.want)
		}
	}
}
