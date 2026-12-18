package devsecops

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	if len(numbers) > 0 {
		rows, err := tx.Query(ctx, `select c.number, coalesce(e.fields->>'`+FieldChangeStart+`', ''), coalesce(e.fields->>'`+FieldChangeEnd+`', '')
			from changes c join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
			where c.number = any($1::text[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))`, numbers)
		if err != nil {
			return nil, nil, err
		}
		var n, st, en string
		if _, err := pgx.ForEachRow(rows, []any{&n, &st, &en}, func() error {
			if s := parseFlexTime(st, false); s != nil {
				f := &ScheduledWindow{Start: *s, Source: "change"}
				if e := parseFlexTime(en, true); e != nil && e.After(*s) {
					f.End = e
				}
				byChange[n] = f
			}
			return nil
		}); err != nil {
			return nil, nil, err
		}
	}
	if len(planIDs) > 0 {
		rows, err := tx.Query(ctx, `select id::text, window_start, window_end from release_plans where id = any($1::uuid[]) and window_start is not null`, planIDs)
		if err != nil {
			return nil, nil, err
		}
		var id string
		var st, en time.Time
		if _, err := pgx.ForEachRow(rows, []any{&id, &st, &en}, func() error {
			e := en.UTC()
			byPlan[id] = &ScheduledWindow{Start: st.UTC(), End: &e, Source: "plan"}
			return nil
		}); err != nil {
			return nil, nil, err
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
	rows, err := tx.Query(ctx, `select p.id::text, p.version, coalesce(ap.title, sp.name, ''), coalesce(p.environment, ''), coalesce(en.is_production, false),
			to_char(p.planned_for, 'YYYY-MM-DD'), coalesce(c.number, '')
		from release_plans p
		left join elements ap on ap.tenant_id = p.tenant_id and ap.id = p.application_id and ap.deleted_at is null
		left join spaces sp on sp.tenant_id = p.tenant_id and sp.id = p.space_id
		left join environments en on en.tenant_id = p.tenant_id and lower(en.name) = p.environment
		left join changes c on c.tenant_id = p.tenant_id and c.id = p.change_id
		where p.status = 'planned' and (p.planned_for is not null or p.window_start is not null or c.number is not null)
		order by p.planned_for nulls last, p.version limit 500`)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (CalendarRelease, error) {
		var x CalendarRelease
		err := r.Scan(&x.ID, &x.Version, &x.Name, &x.Environment, &x.Production, &x.Day, &x.Change)
		return x, err
	})
	if err != nil {
		return nil, err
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
