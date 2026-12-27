package finance

import (
	"testing"

	"regia/internal/modules/finance/internal/allocsql"
)

func TestForecastIsNeverBelowSpentAndOrdered(t *testing.T) {
	bac, ev, ac := int64(100), int64(50), int64(60)
	row := allocsql.ProjectsEarnedValueRow{EvEnabled: true, BacCents: &bac, EvCents: &ev, AcCents: &ac}
	for _, c := range []struct{ spent, ordered, want int64 }{{60, 0, 120}, {110, 30, 140}} {
		x := Totals{ActualCents: c.spent, CommittedCents: c.ordered}
		x.forecastFrom(row)
		if x.ForecastCents == nil || *x.ForecastCents != c.want {
			t.Errorf("speso %d, ordinato %d: previsione %v, attesa %d", c.spent, c.ordered, x.ForecastCents, c.want)
		}
	}
}
