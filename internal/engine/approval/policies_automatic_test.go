package approval

import (
	"errors"
	"testing"

	"regia/internal/engine"
)

func TestAutomaticRuleOnlyForProjectGates(t *testing.T) {
	signed := []Step{{Approvers: []Approver{{Role: "sponsor"}}}}
	for _, c := range []struct {
		name string
		area string
		rule Rule
		code string
	}{
		{"project gate", AreaProjectGate, Rule{Automatic: true}, ""},
		{"with signers", AreaProjectGate, Rule{Automatic: true, Steps: signed}, "validation.who_approves.automatic_steps"},
		{"another area", AreaBudget, Rule{Automatic: true}, "validation.who_approves.automatic_area"},
		{"signed rule", AreaBudget, Rule{Steps: signed}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := checkAutomatic(&PolicySummary{Area: c.area}, 1, c.rule)
			var invalid *engine.ValidationError
			if c.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.As(err, &invalid) || invalid.Code != c.code {
				t.Fatalf("errore: %v", err)
			}
		})
	}
}

func TestPreviewSaysWhenSignaturesChange(t *testing.T) {
	signed := Policy{Rules: []Rule{{Steps: []Step{{Approvers: []Approver{{Role: "sponsor"}}}}}}}
	none := Policy{Rules: []Rule{{Automatic: true}}}
	for _, c := range []struct {
		before, after Policy
		code          string
	}{{signed, none, "signature_dropped"}, {none, signed, "signature_required"}} {
		got := diffPolicies(c.before, c.after, nil, false)
		if len(got) != 1 || got[0].Code != c.code {
			t.Fatalf("differenze: %+v, attesa %s", got, c.code)
		}
	}
	if got := diffPolicies(none, none, nil, false); len(got) != 0 {
		t.Fatalf("nessun cambiamento: %+v", got)
	}
}
