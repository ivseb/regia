package finance

import (
	"math"
	"testing"
)

func str(s string) *string { return &s }

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestEvPlanPlanned(t *testing.T) {
	// 2026-03-02 è un lunedì: la finestra lavorativa va fino a venerdì 6 (5 giorni).
	week := evTask{start: day("2026-03-02"), end: day("2026-03-06"), scheduled: true, weight: 1}
	cases := []struct {
		name  string
		tasks []evTask
		at    string
		want  float64
	}{
		{"nessuna attività", nil, "2026-03-04", 0},
		{"prima dell'inizio", []evTask{week}, "2026-03-01", 0},
		{"primo giorno", []evTask{week}, "2026-03-02", 0.2},
		{"a metà", []evTask{week}, "2026-03-04", 0.6},
		{"nel fine settimana conta fino a venerdì", []evTask{week}, "2026-03-08", 1},
		{"alla fine", []evTask{week}, "2026-03-06", 1},
		{"dopo la fine", []evTask{week}, "2026-04-01", 1},
		{"le attività senza data non contano", []evTask{week, {weight: 10}}, "2026-03-06", 1},
		{"attività pesate", []evTask{
			{start: day("2026-03-02"), end: day("2026-03-02"), scheduled: true, weight: 1},
			{start: day("2026-03-09"), end: day("2026-03-09"), scheduled: true, weight: 3},
		}, "2026-03-03", 0.25},
	}
	for _, c := range cases {
		p := &evPlan{tasks: c.tasks}
		if got := p.planned(day(c.at)); !near(got, c.want) {
			t.Errorf("%s: planned = %v; atteso %v", c.name, got, c.want)
		}
	}
}

func TestEvPlanComplete(t *testing.T) {
	task := func(cat string, w float64) evTask { return evTask{category: cat, weight: w} }
	method := func(m string) *string { return &m }
	cases := []struct {
		name string
		p    evPlan
		want float64
	}{
		{"senza metodo vale la percentuale manuale", evPlan{pct: 42.5, tasks: []evTask{task("done", 1)}}, 42.5},
		{"metodo sconosciuto vale la percentuale manuale", evPlan{method: method("manual"), pct: 10}, 10},
		{"milestone: ogni attività pesa uno, in corso non conta", evPlan{method: method("milestones"), tasks: []evTask{
			task("done", 5), task("in_progress", 5), task("todo", 5), task("cancelled", 5)}}, 33.33},
		{"pacchetti: il peso conta, in corso vale metà", evPlan{method: method("work_packages"), tasks: []evTask{
			task("done", 2), task("in_progress", 2), task("todo", 4)}}, 37.5},
		{"le finestre non contano", evPlan{method: method("work_packages"), tasks: []evTask{
			task("done", 1), task("window", 99)}}, 100},
		{"tutto annullato", evPlan{method: method("milestones"), pct: 77, tasks: []evTask{task("cancelled", 1)}}, 0},
		{"nessuna attività", evPlan{method: method("work_packages"), pct: 77}, 0},
	}
	for _, c := range cases {
		if got := c.p.complete(); !near(got, c.want) {
			t.Errorf("%s: complete = %v; atteso %v", c.name, got, c.want)
		}
	}
}
