package charts

import (
	"testing"
	"time"

	"regia/internal/modules/report/internal/reportsql"
)

var testToday = time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)

func row(id, phase, unit, team, month string, cents int64, days int32) reportsql.ChartRequestsRow {
	return reportsql.ChartRequestsRow{ID: id, Ref: "DEM-" + id, Title: "Request " + id, Phase: phase, UnitID: unit, UnitName: unit,
		TeamID: team, TeamName: team, Month: month, BudgetCents: cents, AgeDays: days}
}

func values(gs []Group) map[string]float64 {
	out := map[string]float64{}
	for _, g := range gs {
		out[g.Key] = g.Value
	}
	return out
}

func TestSummarizePhasesFollowTheProcess(t *testing.T) {
	rows := []reportsql.ChartRequestsRow{
		row("1", "Approval", "Sales", "", "2026-12", 300, 10),
		row("2", "Draft", "Sales", "", "2026-12", 100, 2),
		row("3", "Approval", "Logistics", "", "2026-11", 500, 40),
	}
	d := summarize(rows, Spec{Source: SourceRequests, Measure: MeasureAge, By: ByPhase}, []string{"Draft", "Analysis", "Approval"}, testToday)
	if len(d.Groups) != 2 || d.Groups[0].Key != "Draft" || d.Groups[1].Key != "Approval" || d.Groups[1].Value != 25 {
		t.Fatalf("phases: %+v", d.Groups)
	}
	if d.Total != 17 || d.Count != 3 || len(d.Filters) != 2 || d.Filters[0].Label != "Logistics" {
		t.Fatalf("total %v, count %d, filters %+v", d.Total, d.Count, d.Filters)
	}
	if d.Items[0].Ref != "DEM-3" || d.Items[0].Value != 40 || d.Items[0].Note != "Logistics" {
		t.Fatalf("items: %+v", d.Items)
	}
}

// Una richiesta che tocca due team conta in tutti e due ma una volta sola nel totale.
func TestSummarizeSharedRequestsCountOnceInTheTotal(t *testing.T) {
	rows := []reportsql.ChartRequestsRow{
		row("1", "Draft", "", "Apps", "2026-12", 300, 10),
		row("1", "Draft", "", "Data", "2026-12", 300, 10),
		row("2", "Draft", "", "", "2026-12", 200, 4),
	}
	d := summarize(rows, Spec{Source: SourceRequests, Measure: MeasureBudget, By: ByTeam}, nil, testToday)
	if v := values(d.Groups); v["Apps"] != 300 || v["Data"] != 300 || v[""] != 200 {
		t.Fatalf("groups: %+v", d.Groups)
	}
	if d.Total != 500 || d.Count != 2 || !d.Overlap || d.ItemCount != 2 {
		t.Fatalf("total %v, count %d, overlap %v, items %d", d.Total, d.Count, d.Overlap, d.ItemCount)
	}
	// Il gruppo senza nome si può scegliere: la chiave vuota non vuol dire «nessuna scelta».
	d = summarize(rows, Spec{Source: SourceRequests, Measure: MeasureCount, By: ByTeam, Picked: true}, nil, testToday)
	if d.ItemCount != 1 || d.Items[0].Ref != "DEM-2" || d.Count != 2 {
		t.Fatalf("unnamed group: %+v", d)
	}
}

func TestSummarizeMonthsHaveNoGaps(t *testing.T) {
	rows := []reportsql.ChartRequestsRow{
		row("1", "Draft", "a", "", "2026-09", 0, 90), row("2", "Draft", "a", "", "2026-12", 0, 3), row("3", "Draft", "b", "", "2026-12", 0, 3),
	}
	spec := Spec{Source: SourceRequests, Measure: MeasureCount, By: ByMonth}
	d := summarize(rows, spec, nil, testToday)
	if len(d.Groups) != 4 || d.Groups[1].Key != "2026-10" || d.Groups[1].Value != 0 || d.Groups[3].Value != 2 {
		t.Fatalf("months: %+v", d.Groups)
	}
	d = summarize(append(rows, row("4", "Draft", "a", "", "2019-01", 0, 2900), row("5", "Draft", "a", "", "2020-01", 0, 2500)), spec, nil, testToday)
	if len(d.Groups) != MaxMonths+1 || d.Groups[0].Key != EarlierMonths || d.Groups[0].Value != 2 || d.Groups[1].Key != "2025-01" {
		t.Fatalf("earlier months: %+v", d.Groups)
	}
	spec.Filter = "b"
	if d = summarize(rows, spec, nil, testToday); d.Count != 1 || len(d.Filters) != 2 {
		t.Fatalf("filter: %+v", d)
	}
	if d = summarize(nil, spec, nil, testToday); len(d.Groups) != 0 || d.Groups == nil || d.Items == nil || d.Filters == nil {
		t.Fatalf("empty chart: %+v", d)
	}
}

func TestSpecValidate(t *testing.T) {
	ok := Spec{Source: SourceVulnerabilities, Measure: MeasureAge, By: BySeverity}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []Spec{
		{Source: SourceProjects, Measure: MeasureCount, By: ByPhase},
		{Source: SourceVulnerabilities, Measure: MeasureBudget, By: BySeverity},
		{Source: SourceRequests, Measure: MeasureCount, By: BySeverity},
		{Source: SourceRequests, Measure: MeasureCount, By: ByPhase, Filter: "x"},
	} {
		if s.Validate() == nil {
			t.Errorf("accepted %+v", s)
		}
	}
}

func TestMonthRangeFollowsTheTimezone(t *testing.T) {
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	from, to, err := MonthRange("2026-03", testToday, rome)
	if err != nil || from.UTC().Format(time.RFC3339) != "2026-02-28T23:00:00Z" || to.UTC().Format(time.RFC3339) != "2026-03-31T22:00:00Z" {
		t.Fatalf("march: %v %v %v", from, to, err)
	}
	from, to, err = MonthRange(EarlierMonths, testToday, rome)
	if err != nil || !from.IsZero() || to.Format(time.DateOnly) != "2025-01-01" {
		t.Fatalf("earlier: %v %v %v", from, to, err)
	}
	if _, _, err = MonthRange("boh", testToday, rome); err == nil {
		t.Fatal("accepted an invalid month")
	}
}
