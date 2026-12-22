package numbers

import (
	"testing"

	"regia/internal/modules/projects/core"
)

// Il consumo del budget oltre 25 punti sopra l'avanzamento è un motivo giallo.
func TestSpendAhead(t *testing.T) {
	pct := func(v float64) *float64 { return &v }
	cases := []struct {
		name     string
		consumed *float64
		progress float64
		signal   string
		reason   bool
	}{
		{"in linea", pct(40), 35, "green", false},
		{"esattamente 25 punti", pct(50), 25, "green", false},
		{"oltre 25 punti", pct(60), 25, "amber", true},
		{"senza budget", nil, 0, "green", false},
	}
	for _, c := range cases {
		n := Numbers{Progress: c.progress, Signal: "green", Reasons: []string{}, Budget: &core.Budget{ConsumptionPct: c.consumed}}
		ApplySpendAhead(&n)
		if n.Signal != c.signal || (len(n.Reasons) == 1 && n.Reasons[0] == "spend_ahead") != c.reason {
			t.Errorf("%s: semaforo %s motivi %v", c.name, n.Signal, n.Reasons)
		}
		if c.reason && (n.SpendAhead == nil || n.SpendAhead.ConsumptionPct != 60 || n.SpendAhead.ProgressPct != 25) {
			t.Errorf("%s: percentuali %+v", c.name, n.SpendAhead)
		}
	}
	// Un rosso resta rosso: il giallo non lo attenua.
	n := Numbers{Progress: 10, Signal: "red", Reasons: []string{"past_target"}, Budget: &core.Budget{ConsumptionPct: func() *float64 { v := 80.0; return &v }()}}
	ApplySpendAhead(&n)
	if n.Signal != "red" || len(n.Reasons) != 2 {
		t.Errorf("rosso: %s %v", n.Signal, n.Reasons)
	}
}
