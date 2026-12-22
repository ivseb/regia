package release

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// ScopeDependency è una dipendenza esplicita di un elemento leggibile del piano.
type ScopeDependency struct {
	Source string `json:"source"`
	Key    string `json:"key"`
	State  string `json:"state"`
	Done   bool   `json:"done"`
}

func (s *Service) scopeLinks(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *ReleaseDetail, ids []string, ch *vulns.ChangeRef) error {
	if len(ids) > 0 {
		related, err := releasesql.New(tx).ScopeDependencies(ctx, ids)
		if err != nil {
			return err
		}
		for _, x := range related {
			ok, err := s.Eng.CanRead(ctx, tx, actor, x.TargetID)
			if err != nil {
				return err
			}
			if ok {
				d.Dependencies = append(d.Dependencies, ScopeDependency{Source: sqlval.Deref(x.Source), Key: sqlval.Deref(x.Target), State: x.State, Done: x.Done})
			}
		}
	}
	if ch != nil && ch.ElementKey != nil && ch.ElementID != nil && d.ScheduledWindow != nil {
		ok, err := s.Eng.CanRead(ctx, tx, actor, *ch.ElementID)
		if err != nil || !ok {
			return err
		}
		d.Conflicts, err = s.VisibleChangeConflicts(ctx, tx, actor, *ch.ElementKey, d.ScheduledWindow.Start)
		return err
	}
	return nil
}

// VisibleChangeConflicts applica le regole del calendario ed esclude il dettaglio
// dei conflitti che rimandano a change non leggibili dall'attore.
func (s *Service) VisibleChangeConflicts(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, start time.Time) ([]CalendarConflict, error) {
	loc, _ := time.LoadLocation("Europe/Rome")
	day := start.In(loc).Format(time.DateOnly)
	cal, err := s.ChangeCalendar(ctx, tx, day, day)
	if err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for _, c := range cal.Changes {
		ids[c.Key] = c.ID
	}
	out := []CalendarConflict{}
	for _, c := range cal.Conflicts {
		if !slices.Contains(c.Changes, key) {
			continue
		}
		visible := true
		for _, ref := range c.Changes {
			id := ids[ref]
			if id == "" {
				visible = false
				break
			}
			ok, err := s.Eng.CanRead(ctx, tx, actor, id)
			if err != nil {
				return nil, err
			}
			if !ok {
				visible = false
				break
			}
		}
		if visible {
			out = append(out, c)
		}
	}
	return out, nil
}
