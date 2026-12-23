package charts

import (
	"slices"
	"testing"
	"time"
)

func keys(gs []Group) []string {
	out := []string{}
	for _, g := range gs {
		out = append(out, g.Key)
	}
	return out
}

func days(n int) *int { return &n }

func testProjects() []Project {
	stores := Option{Key: "p1", Label: "Stores"}
	return []Project{
		{ID: "1", Ref: "PRJ-1", Title: "Warehouse", Signal: "red", Program: stores, End: "2027-02-26", Late: days(14), ShowsBudget: true, Approved: 28000, Spent: 21000},
		{ID: "2", Ref: "PRJ-2", Title: "Labels", Signal: "green", Program: stores, End: "2027-01-12", Late: days(-3), ShowsBudget: true, Approved: 10000, Spent: 11000},
		{ID: "3", Ref: "PRJ-3", Title: "Shifts", Signal: "none"},
		{ID: "4", Ref: "PRJ-4", Title: "Archive", Signal: "amber", End: "2019-05-31"},
		{ID: "5", Ref: "PRJ-5", Title: "Moon base", Signal: "green", End: "2099-01-01", Approved: 900},
	}
}

func TestProjectsBySignalFollowTheirOrder(t *testing.T) {
	d, err := Projects(testProjects(), Spec{Source: SourceProjects, Measure: MeasureCount, By: BySignal}, testToday)
	if err != nil || !slices.Equal(keys(d.Groups), []string{"red", "amber", "green", "none"}) || d.Count != 5 {
		t.Fatalf("signals: %+v %v", d, err)
	}
	// Prima chi finisce prima, in coda chi non ha una data.
	if d.Items[0].Ref != "PRJ-4" || d.Items[4].Ref != "PRJ-3" || d.Items[1].Day != "2027-01-12" {
		t.Fatalf("items: %+v", d.Items)
	}
}

// Una data lontanissima non allunga il grafico di secoli e una passata non lo fa partire da lì.
func TestProjectsByMonthStayInRange(t *testing.T) {
	d, err := Projects(testProjects(), Spec{Source: SourceProjects, Measure: MeasureCount, By: ByMonth}, testToday)
	if err != nil {
		t.Fatal(err)
	}
	k := keys(d.Groups)
	if k[0] != EarlierMonths || k[1] != "2025-01" || k[len(k)-3] != "2027-02" || k[len(k)-2] != LaterMonths || k[len(k)-1] != "" {
		t.Fatalf("months: %v", k)
	}
}

func TestProjectsLateAndSpentCountOnlyWhatCanBeCompared(t *testing.T) {
	d, _ := Projects(testProjects(), Spec{Source: SourceProjects, Measure: MeasureLate, By: ByProgram}, testToday)
	if d.Count != 2 || d.Total != 7 {
		t.Fatalf("an early project counts as on time, one without a plan does not count: %+v", d)
	}
	d, _ = Projects(testProjects(), Spec{Source: SourceProjects, Measure: MeasureSpent, By: ByProject}, testToday)
	if d.Count != 2 || d.Total != 84.2 || d.Part != 32000 || d.Whole != 38000 || d.Groups[0].Value != 110 || d.Locked != nil {
		t.Fatalf("spent: %+v", d)
	}
	hidden := testProjects()[2:]
	d, _ = Projects(hidden, Spec{Source: SourceProjects, Measure: MeasureSpent, By: ByProject}, testToday)
	if d.Count != 0 || !slices.Equal(d.Locked, []string{MeasureSpent}) {
		t.Fatalf("a budget nobody may see: %+v", d)
	}
}

func TestReleasesByMonthAndShareOfFailures(t *testing.T) {
	rome, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	tills, web := Option{Key: "a1", Label: "Tills"}, Option{Key: "a2", Label: "Web"}
	rows := []Release{
		{ID: "1", Title: "tills 1", App: tills, Outcome: OutcomeGood, At: time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC)},
		{ID: "2", Title: "tills 2", App: tills, Outcome: OutcomeReverted, At: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)},
		{ID: "3", Title: "web 1", App: web, Outcome: OutcomeGood, At: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)},
	}
	spec := Spec{Source: SourceReleases, Measure: MeasureCount, By: ByMonth, Months: 3}
	d, err := Releases(rows, spec, testToday, rome)
	if err != nil || !slices.Equal(keys(d.Groups), []string{"2026-10", "2026-11", "2026-12"}) || d.Groups[2].Value != 3 {
		t.Fatalf("the month is the local one and empty months stay: %+v %v", d, err)
	}
	spec.Measure, spec.By = MeasureFailed, ByApplication
	d, _ = Releases(rows, spec, testToday, rome)
	if d.Total != 33.3 || d.Groups[0].Key != "a1" || d.Groups[0].Value != 50 || d.Groups[0].Part != 1 || d.Groups[0].Whole != 2 || d.Items[0].ID != "2" {
		t.Fatalf("failures: %+v", d)
	}
	spec.By = ByOutcome
	if spec.Validate() == nil {
		t.Fatal("the share of failures by outcome says nothing")
	}
}

func TestHoursOfAnActivityAddUp(t *testing.T) {
	const dataTeam = "6f1f3a52-2f3e-4c59-9a0b-0d6a1c0a7b11"
	data, apps := Option{Key: dataTeam, Label: "Data"}, Option{Key: "t2", Label: "Apps"}
	rows := []Hours{
		{ID: "1", Ref: "DAT-1", Key: "2026-11", Team: data, Request: "Warehouse", Minutes: 600, Cents: 5000, Unpriced: 60},
		{ID: "1", Ref: "DAT-1", Key: "2026-12", Team: data, Request: "Warehouse", Minutes: 300, Cents: 2500},
		{ID: "2", Ref: "APP-1", Key: "2026-12", Team: apps, Minutes: 120, Cents: 1000, Unpriced: 120},
	}
	spec := Spec{Source: SourceHours, Measure: MeasureHours, By: ByMonth, Months: 3}
	d, err := HoursChart(rows, spec, HoursScope{Who: "all", Cost: true}, testToday)
	if err != nil || d.Total != 1020 || d.Count != 2 || d.Overlap || d.Items[0].Value != 900 || len(d.Groups) != 3 || d.Locked != nil {
		t.Fatalf("hours: %+v %v", d, err)
	}
	spec.Measure, spec.Filter = MeasureCost, dataTeam
	if d, _ = HoursChart(rows, spec, HoursScope{Who: "all", Cost: true}, testToday); d.Total != 7500 || d.Unpriced != 60 || len(d.Filters) != 2 {
		t.Fatalf("cost of one team: %+v", d)
	}
	spec.Measure, spec.Filter = MeasureHours, ""
	if d, _ = HoursChart(rows, spec, HoursScope{Who: "own"}, testToday); len(d.Filters) != 0 || !slices.Equal(d.Locked, []string{MeasureCost}) {
		t.Fatalf("own hours: %+v", d)
	}
	for _, bad := range []Spec{
		{Source: SourceHours, Measure: MeasureEstimate, By: ByMonth, Months: 3},
		{Source: SourceHours, Measure: MeasureEstimate, By: ByPerson, Months: 3},
		{Source: SourceHours, Measure: MeasureHours, By: ByTeam},
		{Source: SourceHours, Measure: MeasureHours, By: ByTeam, Months: 5},
	} {
		if bad.Validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestHoursAgainstTheEstimate(t *testing.T) {
	rows := []Hours{
		{ID: "1", Key: "r1", Minutes: 7200, Estimate: 6000}, {ID: "2", Key: "r1", Minutes: 600, Estimate: 6000}, {ID: "3", Key: "r2", Minutes: 300, Estimate: 600},
	}
	d, err := HoursChart(rows, Spec{Source: SourceHours, Measure: MeasureEstimate, By: ByRequest, Months: 6}, HoursScope{Who: "all"}, testToday)
	if err != nil || d.Groups[0].Key != "r1" || d.Groups[0].Value != 65 || d.Items[0].Value != 120 || d.Part != 8100 || d.Whole != 12600 {
		t.Fatalf("estimate: %+v %v", d, err)
	}
}
