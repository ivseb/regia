package numbers

import (
	"strings"
	"testing"

	"regia/internal/modules/projects/core"
)

func TestSortListKeepsMissingLastBothWays(t *testing.T) {
	p := func(s string) *string { return &s }
	list := []Summary{
		{Key: "a", Title: "zeta", Signal: "green", Progress: 10, PM: p("Ugo"), Start: p("2026-03-01"), Late: 1, NextMilestone: &core.ItemRef{Date: p("2026-09-01")}},
		{Key: "b", Title: "Beta", Signal: "none", Progress: 90, Coordinators: "Ada", End: p("2026-01-01")},
		{Key: "c", Title: "alfa", Signal: "red", Progress: 50, Late: 4, NextMilestone: &core.ItemRef{Date: p("2026-05-01")}},
		{Key: "d", Title: "gamma", Signal: "amber", Progress: 50, PM: p("bruno"), Start: p("2026-02-01"), NextMilestone: &core.ItemRef{}},
	}
	for column, want := range map[string][2]string{
		"title":    {"cbda", "adbc"},
		"signal":   {"adcb", "cdab"},
		"progress": {"acdb", "bcda"},
		"lead":     {"bdac", "adbc"},
		"dates":    {"bdac", "adbc"},
		"next":     {"cabd", "acbd"},
		"late":     {"bdac", "cabd"},
		"":         {"abcd", "abcd"},
	} {
		for i, desc := range []bool{false, true} {
			items := append([]Summary{}, list...)
			sortList(items, column, desc)
			var got strings.Builder
			for _, x := range items {
				got.WriteString(x.Key)
			}
			if got.String() != want[i] {
				t.Errorf("%q desc=%v: %s, want %s", column, desc, got.String(), want[i])
			}
		}
	}
	if len(listColumns) != 7 {
		t.Errorf("every sortable column needs a case here: %d columns", len(listColumns))
	}
}
