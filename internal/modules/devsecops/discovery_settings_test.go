package devsecops

import (
	"slices"
	"testing"
)

func TestDiscoveryGateEvidence(t *testing.T) {
	p := GatePolicy{Environment: "prod", Mode: "block", Rules: []GateRule{
		{Kind: RuleChecks, Enabled: true, Level: "warn"},
		{Kind: RuleWindow, Enabled: true, Level: "block"},
		{Kind: RuleAcceptance, Enabled: false, Level: "block"},
		{Kind: RuleChecks, Enabled: true, Level: "block"},
	}}
	g := gateEvidence(p)
	if !slices.Equal(g.Enabled, []string{RuleWindow, RuleChecks, RuleChecks}) || !slices.Equal(g.WarningOnly, []string{RuleChecks}) {
		t.Fatal(g)
	}
	p.Mode = "warn"
	if g = gateEvidence(p); g.Mode != "warn" || len(g.Enabled) != 3 || len(g.WarningOnly) != 0 {
		t.Fatal(g)
	}
	p.Mode = "off"
	if g = gateEvidence(p); g.Mode != "off" || len(g.Enabled) != 0 || len(g.WarningOnly) != 0 {
		t.Fatal(g)
	}
}
