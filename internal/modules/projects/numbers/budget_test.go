package numbers

import (
	"testing"

	"regia/internal/modules/projects/core"
)

func i64(v int64) *int64 { return &v }

func TestBudgetVariance(t *testing.T) {
	base := &core.Budget{Currency: "EUR", ApprovedCents: i64(100_000)}
	cases := []struct {
		name string
		cur  *core.Budget
		want *float64
	}{
		{"forecast sopra l'approvato della baseline", &core.Budget{Currency: "EUR", ApprovedCents: i64(100_000), ForecastCents: i64(106_000)}, ptr(6.0)},
		{"solo approvato, invariato", &core.Budget{Currency: "EUR", ApprovedCents: i64(100_000)}, ptr(0.0)},
		{"sotto la baseline", &core.Budget{Currency: "EUR", ForecastCents: i64(90_000)}, ptr(-10.0)},
		{"valuta diversa", &core.Budget{Currency: "USD", ForecastCents: i64(200_000)}, nil},
		{"senza importi", &core.Budget{Currency: "EUR"}, nil},
	}
	for _, c := range cases {
		got := BudgetVariance(base, c.cur)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: %v, atteso %v", c.name, deref64(got), deref64(c.want))
		}
	}
	if BudgetVariance(&core.Budget{Currency: "EUR", ApprovedCents: i64(0)}, &core.Budget{Currency: "EUR", ApprovedCents: i64(5)}) != nil {
		t.Error("baseline a zero: lo scostamento non ha senso")
	}
}

func ptr(v float64) *float64 { return &v }

func deref64(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}
