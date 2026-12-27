// Package evplan calcola il piano dell'earned value: quanto lavoro doveva essere concluso a una data e quanto lo è.
package evplan

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/calendar"
)

// Task è un'attività del piano: la finestra, se è datata, il peso e lo stato.
type Task struct {
	Start, End time.Time
	Scheduled  bool
	Weight     float64
	Category   string
}

// Plan è il piano di un progetto: le scelte dell'earned value, il budget di riferimento (BAC, in centesimi) e le attività.
type Plan struct {
	Enabled    bool
	Method     *string
	Percent    float64
	Baseline   *string
	BAC        int64
	Tasks      []Task
	Start, End *time.Time
}

// Load legge il piano di un progetto: impostazioni, budget di riferimento e impatti datati.
func Load(ctx context.Context, tx pgx.Tx, elementID string) (*Plan, error) {
	p := &Plan{}
	q := allocsql.New(tx)
	cfg, err := q.EvSettings(ctx, elementID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	p.Enabled, p.Method, p.Percent, p.Baseline = cfg.EvEnabled, cfg.EvMethod, cfg.PercentComplete, cfg.BaselineBudgetID
	// BAC: totale effettivo della baseline indicata, altrimenti dei budget approvati correnti.
	if p.BAC, err = q.EvBac(ctx, allocsql.EvBacParams{Baseline: p.Baseline, ElementID: elementID}); err != nil {
		return nil, err
	}
	rs, err := q.EvImpacts(ctx, elementID)
	if err != nil {
		return nil, err
	}
	p.Tasks = tasksOf(rs)
	if err := addWindowTask(ctx, q, p, elementID); err != nil {
		return nil, err
	}
	p.Start, p.End = scheduledBounds(p.Tasks)
	return p, nil
}

// tasksOf trasforma gli impatti della richiesta in attività con peso (giorni indicati o giorni lavorativi della finestra).
func tasksOf(rs []allocsql.EvImpactsRow) []Task {
	var tasks []Task
	for _, r := range rs {
		t := Task{Category: r.Category, Weight: 1}
		if r.StartAt != nil && r.DueAt != nil && !r.DueAt.Before(*r.StartAt) {
			t.Start, t.End, t.Scheduled = calendar.Day(*r.StartAt), calendar.Day(*r.DueAt), true
			t.Weight = float64(max(calendar.Workdays(t.Start, t.End), 1))
		}
		if r.Days != nil && *r.Days > 0 {
			t.Weight = *r.Days
		}
		tasks = append(tasks, t)
	}
	return tasks
}

// addWindowTask, se nessun impatto è datato, aggiunge come unica attività la finestra della richiesta.
func addWindowTask(ctx context.Context, q *allocsql.Queries, p *Plan, elementID string) error {
	scheduled := 0
	for _, t := range p.Tasks {
		if t.Scheduled {
			scheduled++
		}
	}
	if scheduled == 0 {
		// Nessun impatto datato: la finestra della richiesta.
		w, err := q.ElementWindow(ctx, elementID)
		if err != nil {
			return err
		}
		if w.StartAt != nil && w.DueAt != nil && !w.DueAt.Before(*w.StartAt) {
			p.Tasks = append(p.Tasks, Task{Start: calendar.Day(*w.StartAt), End: calendar.Day(*w.DueAt), Scheduled: true, Weight: 1, Category: "window"})
		}
	}
	return nil
}

// scheduledBounds dà il primo giorno e l'ultimo delle attività datate (nil se non ce n'è).
func scheduledBounds(tasks []Task) (start, end *time.Time) {
	for _, t := range tasks {
		if !t.Scheduled {
			continue
		}
		if start == nil || t.Start.Before(*start) {
			v := t.Start
			start = &v
		}
		if end == nil || t.End.After(*end) {
			v := t.End
			end = &v
		}
	}
	return start, end
}

// Planned è la quota di lavoro pianificata conclusa alla data d (0..1).
func (p *Plan) Planned(d time.Time) float64 {
	d = calendar.Day(d)
	var done, total float64
	for _, t := range p.Tasks {
		if !t.Scheduled {
			continue
		}
		total += t.Weight
		switch {
		case d.Before(t.Start):
		case !d.Before(t.End):
			done += t.Weight
		default:
			all := calendar.Workdays(t.Start, t.End)
			if all > 0 {
				done += t.Weight * float64(calendar.Workdays(t.Start, d)) / float64(all)
			}
		}
	}
	if total == 0 {
		return 0
	}
	return done / total
}

// Complete è la percentuale di completamento (0..100) secondo il metodo.
func (p *Plan) Complete() float64 {
	if p.Method == nil {
		return p.Percent
	}
	switch *p.Method {
	case "milestones", "work_packages":
		var done, total float64
		for _, t := range p.Tasks {
			if t.Category == "cancelled" || t.Category == "window" {
				continue
			}
			w := t.Weight
			if *p.Method == "milestones" {
				w = 1
			}
			total += w
			switch t.Category {
			case "done":
				done += w
			case "in_progress":
				if *p.Method == "work_packages" {
					done += w / 2
				}
			}
		}
		if total == 0 {
			return 0
		}
		return math.Round(10000*done/total) / 100
	}
	return p.Percent
}
