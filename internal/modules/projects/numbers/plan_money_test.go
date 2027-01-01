package numbers

import (
	"slices"
	"testing"

	"regia/internal/modules/projects/core"
)

// Un piano che costa più dei soldi toglie il verde da solo, anche quando tutto il resto è in regola; il rosso resta rosso.
func TestPlanOverBudgetIsNeverGreen(t *testing.T) {
	approved := int64(9_000_000)
	for _, c := range []struct {
		name         string
		cost         int64
		before, want string
		noted        bool
	}{
		{"over", 9_500_000, "green", "amber", true},
		{"over and late", 9_500_000, "red", "red", true},
		{"within", 9_000_000, "green", "green", false},
	} {
		n := &Numbers{Signal: c.before, PlanMoney: &core.PlanMoney{CostCents: c.cost, Parts: 1, ApprovedCents: &approved}}
		n.notePlanMoney()
		if n.Signal != c.want || slices.Contains(n.Reasons, "plan_over_budget") != c.noted {
			t.Errorf("%s: %s %v", c.name, n.Signal, n.Reasons)
		}
	}
	n := &Numbers{Signal: "green"}
	if n.notePlanMoney(); n.Signal != "green" {
		t.Errorf("senza piano o budget: %s", n.Signal)
	}
}
