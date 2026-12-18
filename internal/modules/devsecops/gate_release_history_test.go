package devsecops

import "testing"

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
			if a := acceptedBy(oggi, tt.installed, tt.recorded); a != nil {
				got = a.How
			}
			if got != tt.want {
				t.Fatalf("ottenuto %q, atteso %q", got, tt.want)
			}
		})
	}
}
