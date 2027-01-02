package timesheet

import (
	"slices"
	"testing"
)

func TestPeriodsAreInTimeOrder(t *testing.T) {
	byHours := []aggRow{{k1: "2026-03", k2: "b", minutes: 90}, {k1: "2026-01", k2: "a", minutes: 60}, {k1: "2026-02", k2: "c", minutes: 30}}
	keys := func(dims ...string) []string {
		rows := slices.Clone(byHours)
		if len(dims) == 2 && dims[1] == "month" {
			for i := range rows {
				rows[i].k1, rows[i].k2 = rows[i].k2, rows[i].k1
			}
		}
		sortRows(rows, dims)
		var out []string
		for _, r := range rows {
			out = append(out, r.k1+"/"+r.k2)
		}
		return out
	}
	for _, c := range []struct {
		dims, want []string
	}{
		{[]string{"month"}, []string{"2026-01/a", "2026-02/c", "2026-03/b"}},
		{[]string{"person", "month"}, []string{"a/2026-01", "c/2026-02", "b/2026-03"}},
		{[]string{"month", "person"}, []string{"2026-03/b", "2026-01/a", "2026-02/c"}},
		// A parità di ore decide il nome.
		{[]string{"person"}, []string{"2026-03/b", "2026-01/a", "2026-02/c"}},
	} {
		if got := keys(c.dims...); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, attese %v", c.dims, got, c.want)
		}
	}
}
