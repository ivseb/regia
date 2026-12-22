package devsecops

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/plansql"
)

// La finestra di un rilascio: quando esce, con data e ora di inizio e di fine.
// Se il rilascio ha un change con la finestra compilata (campi finestra_inizio e finestra_fine dell'elemento
// del change) vale quella; altrimenti quella scritta sul rilascio pianificato (release_plans.window_*).

// ScheduledWindow è la finestra di un rilascio. End nil: il change dice solo l'inizio.
type ScheduledWindow struct {
	Start  time.Time  `json:"start"`
	End    *time.Time `json:"end"`
	Source string     `json:"source"` // change | plan
}

// planWindow legge la finestra scritta sul piano: inizio e fine (RFC 3339) insieme o nessuna.
func planWindow(start, end string) (s, e any, err error) {
	start, end = strings.TrimSpace(start), strings.TrimSpace(end)
	if start == "" && end == "" {
		return nil, nil, nil
	}
	if start == "" || end == "" {
		return nil, nil, engine.Required("window_end", "la finestra ha un inizio e una fine: indicali tutti e due")
	}
	ts, err1 := time.Parse(time.RFC3339, start)
	if err1 != nil {
		return nil, nil, engine.DateInvalid("window_start", "inizio della finestra non valido: %s", start)
	}
	te, err2 := time.Parse(time.RFC3339, end)
	if err2 != nil {
		return nil, nil, engine.DateInvalid("window_end", "fine della finestra non valida: %s", end)
	}
	if !te.After(ts) {
		return nil, nil, engine.InvalidCode("validation.devsecops.window_order", "window_end", "la finestra deve finire dopo l'inizio")
	}
	return ts.UTC(), te.UTC(), nil
}

// windows dà la finestra per numero di change e per piano: quella del change prevale su quella del piano.
func windows(ctx context.Context, tx pgx.Tx, numbers, planIDs []string) (byChange, byPlan map[string]*ScheduledWindow, err error) {
	byChange, byPlan = map[string]*ScheduledWindow{}, map[string]*ScheduledWindow{}
	q := plansql.New(tx)
	if len(numbers) > 0 {
		rows, err := q.ChangeWindows(ctx, plansql.ChangeWindowsParams{StartKey: FieldChangeStart, EndKey: FieldChangeEnd, Numbers: numbers})
		if err != nil {
			return nil, nil, err
		}
		for _, r := range rows {
			if s := parseFlexTime(r.WindowStart, false); s != nil {
				f := &ScheduledWindow{Start: *s, Source: "change"}
				if e := parseFlexTime(r.WindowEnd, true); e != nil && e.After(*s) {
					f.End = e
				}
				byChange[r.Number] = f
			}
		}
	}
	if len(planIDs) > 0 {
		rows, err := q.PlanWindows(ctx, planIDs)
		if err != nil {
			return nil, nil, err
		}
		for _, r := range rows {
			w := &ScheduledWindow{Start: r.WindowStart.UTC(), Source: "plan"}
			if r.WindowEnd != nil {
				e := r.WindowEnd.UTC()
				w.End = &e
			}
			byPlan[r.ID] = w
		}
	}
	return byChange, byPlan, nil
}

// CalendarRelease è un rilascio pianificato nel calendario: il giorno previsto e, se si sa, la finestra.
type CalendarRelease struct {
	ID              string           `json:"id"`
	Version         string           `json:"version"`
	Name            string           `json:"name"` // applicazione o spazio
	Environment     string           `json:"environment"`
	Production      bool             `json:"production"`
	Day             *string          `json:"day"` // AAAA-MM-GG
	ScheduledWindow *ScheduledWindow `json:"scheduled_window"`
	Change          string           `json:"change"`
}

// calendarReleases: i rilasci pianificati con il giorno previsto o la finestra dentro l'intervallo.
func calendarReleases(ctx context.Context, tx pgx.Tx, start, end time.Time) ([]CalendarRelease, error) {
	rows, err := plansql.New(tx).CalendarReleases(ctx)
	if err != nil {
		return nil, err
	}
	all := make([]CalendarRelease, 0, len(rows))
	for _, r := range rows {
		all = append(all, CalendarRelease{ID: r.ID, Version: r.Version, Name: r.Name, Environment: r.Environment,
			Production: r.Production, Day: r.Day, Change: r.Change})
	}
	numbers, ids := []string{}, []string{}
	for _, x := range all {
		ids = append(ids, x.ID)
		if x.Change != "" {
			numbers = append(numbers, x.Change)
		}
	}
	byChange, byPlan, err := windows(ctx, tx, numbers, ids)
	if err != nil {
		return nil, err
	}
	out := []CalendarRelease{}
	for _, x := range all {
		x.ScheduledWindow = byChange[x.Change]
		if x.ScheduledWindow == nil {
			x.ScheduledWindow = byPlan[x.ID]
		}
		var from, to time.Time
		switch {
		case x.ScheduledWindow != nil:
			from, to = x.ScheduledWindow.Start, x.ScheduledWindow.Start.Add(time.Hour)
			if x.ScheduledWindow.End != nil {
				to = *x.ScheduledWindow.End
			}
		case x.Day != nil:
			d, _ := time.Parse(time.DateOnly, *x.Day)
			from, to = d, d.Add(24*time.Hour)
		default:
			continue
		}
		if !to.After(start) || !from.Before(end) {
			continue
		}
		out = append(out, x)
	}
	return out, nil
}
