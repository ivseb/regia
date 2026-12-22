package supplier

import (
	"testing"

	"regia/internal/modules/projects/plan"
)

// Avanzamento dai SAL accettati: la percentuale dichiarata, oppure gli importi accettati fin lì
// sul valore del contratto; vale l'ultimo SAL che porta un valore.
func TestClaimProgress(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	i := func(v int64) *int64 { return &v }
	contract := i(400_000)
	cases := []struct {
		name     string
		claims   []plan.ClaimRow
		contract *int64
		want     *float64
	}{
		{"nessun SAL", nil, contract, nil},
		{"percentuale", []plan.ClaimRow{{Percent: f(25)}, {Percent: f(60)}}, contract, f(60)},
		{"importi sul contratto", []plan.ClaimRow{{Amount: i(100_000)}, {Amount: i(140_000)}}, contract, f(60)},
		{"misti: l'importo somma anche i SAL a percentuale", []plan.ClaimRow{{Percent: f(25), Amount: i(100_000)}, {Amount: i(100_000)}}, contract, f(50)},
		{"oltre il contratto si ferma a 100", []plan.ClaimRow{{Amount: i(500_000)}}, contract, f(100)},
		{"importi senza contratto: nessun valore", []plan.ClaimRow{{Amount: i(100_000)}}, nil, nil},
		{"l'ultimo senza valore lascia il precedente", []plan.ClaimRow{{Percent: f(30)}, {Amount: i(10)}}, nil, f(30)},
	}
	for _, c := range cases {
		got := plan.ClaimProgress(c.claims, c.contract)
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %v, atteso %v", c.name, deref64(got), deref64(c.want))
		}
	}
}

func deref64(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}
