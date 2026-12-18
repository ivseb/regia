package devsecops

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
)

// ScopeDependency è una dipendenza esplicita di un elemento leggibile del piano.
type ScopeDependency struct {
	Source string `json:"source"`
	Key    string `json:"key"`
	State  string `json:"state"`
	Done   bool   `json:"done"`
}

func (s *Service) scopeLinks(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *ReleaseDetail, ids []string, ch *ChangeRef) error {
	if len(ids) > 0 {
		rows, err := tx.Query(ctx, `select distinct a.ref,b.id::text,b.ref,coalesce(o.name,''),coalesce(o.category='done',false)
    from relations r join relation_types rt on rt.tenant_id=r.tenant_id and rt.id=r.type_id and rt.key='depends_on'
    join elements a on a.tenant_id=r.tenant_id and a.id=r.source_id
    join elements b on b.tenant_id=r.tenant_id and b.id=r.target_id
    left join options o on o.tenant_id=b.tenant_id and o.id=b.state_id
    where r.source_id=any($1::uuid[]) and b.deleted_at is null and b.ref is not null and a.ref is not null
    order by 1,3,2`, ids)
		if err != nil {
			return err
		}
		type dep struct {
			ScopeDependency
			id string
		}
		related, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dep, error) {
			var x dep
			err := row.Scan(&x.Source, &x.id, &x.Key, &x.State, &x.Done)
			return x, err
		})
		if err != nil {
			return err
		}
		for _, x := range related {
			ok, err := s.eng.CanRead(ctx, tx, actor, x.id)
			if err != nil {
				return err
			}
			if ok {
				d.Dependencies = append(d.Dependencies, x.ScopeDependency)
			}
		}
	}
	if ch != nil && ch.ElementKey != nil && ch.ElementID != nil && d.ScheduledWindow != nil {
		ok, err := s.eng.CanRead(ctx, tx, actor, *ch.ElementID)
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
			ok, err := s.eng.CanRead(ctx, tx, actor, id)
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
