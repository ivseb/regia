package todo

import "testing"

// «Budget da preparare»: un budget respinto esce da «Da fare», uno rinviato resta e lo dice.
func TestBudgetAskNote(t *testing.T) {
	for _, c := range []struct {
		state, outcome, note string
		show                 bool
	}{
		{"nessuno", "", "nessuno", true},
		{"bozza", "", "bozza", true},
		{"bozza", "withdrawn", "bozza", true},
		{"bozza", "deferred", "rinviato", true},
		{"bozza", "rejected", "", false},
	} {
		if note, show := BudgetAskNote(c.state, c.outcome); note != c.note || show != c.show {
			t.Fatalf("%s/%s: %q %v", c.state, c.outcome, note, show)
		}
	}
}
