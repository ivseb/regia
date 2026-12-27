package evplan

import (
	"math"
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestPlanPlanned(t *testing.T) {
	// 2026-03-02 è un lunedì: la finestra lavorativa va fino a venerdì 6 (5 giorni).
	week := Task{Start: day("2026-03-02"), End: day("2026-03-06"), Scheduled: true, Weight: 1}
	cases := []struct {
		name  string
		tasks []Task
		at    string
		want  float64
	}{
		{"nessuna attività", nil, "2026-03-04", 0},
		{"prima dell'inizio", []Task{week}, "2026-03-01", 0},
		{"primo giorno", []Task{week}, "2026-03-02", 0.2},
		{"a metà", []Task{week}, "2026-03-04", 0.6},
		{"nel fine settimana conta fino a venerdì", []Task{week}, "2026-03-08", 1},
		{"alla fine", []Task{week}, "2026-03-06", 1},
		{"dopo la fine", []Task{week}, "2026-04-01", 1},
		{"le attività senza data non contano", []Task{week, {Weight: 10}}, "2026-03-06", 1},
		{"attività pesate", []Task{
			{Start: day("2026-03-02"), End: day("2026-03-02"), Scheduled: true, Weight: 1},
			{Start: day("2026-03-09"), End: day("2026-03-09"), Scheduled: true, Weight: 3},
		}, "2026-03-03", 0.25},
	}
	for _, c := range cases {
		p := &Plan{Tasks: c.tasks}
		if got := p.Planned(day(c.at)); !near(got, c.want) {
			t.Errorf("%s: planned = %v; atteso %v", c.name, got, c.want)
		}
	}
}

func TestPlanComplete(t *testing.T) {
	task := func(cat string, w float64) Task { return Task{Category: cat, Weight: w} }
	method := func(m string) *string { return &m }
	cases := []struct {
		name string
		p    Plan
		want float64
	}{
		{"senza metodo vale la percentuale manuale", Plan{Percent: 42.5, Tasks: []Task{task("done", 1)}}, 42.5},
		{"metodo sconosciuto vale la percentuale manuale", Plan{Method: method("manual"), Percent: 10}, 10},
		{"milestone: ogni attività pesa uno, in corso non conta", Plan{Method: method("milestones"), Tasks: []Task{
			task("done", 5), task("in_progress", 5), task("todo", 5), task("cancelled", 5)}}, 33.33},
		{"pacchetti: il peso conta, in corso vale metà", Plan{Method: method("work_packages"), Tasks: []Task{
			task("done", 2), task("in_progress", 2), task("todo", 4)}}, 37.5},
		{"le finestre non contano", Plan{Method: method("work_packages"), Tasks: []Task{
			task("done", 1), task("window", 99)}}, 100},
		{"tutto annullato", Plan{Method: method("milestones"), Percent: 77, Tasks: []Task{task("cancelled", 1)}}, 0},
		{"nessuna attività", Plan{Method: method("work_packages"), Percent: 77}, 0},
	}
	for _, c := range cases {
		if got := c.p.Complete(); !near(got, c.want) {
			t.Errorf("%s: complete = %v; atteso %v", c.name, got, c.want)
		}
	}
}
