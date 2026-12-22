//go:build devtools

package bench

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/work"
	"regia/internal/platform/db"
)

// BigRequestTitle identifica la richiesta grande (matrice dei requisiti 300 × 30).
const BigRequestTitle = "Programma di trasformazione digitale (benchmark)"

const (
	benchTeams = 12
	benchApps  = 60
)

type state struct{ id, cat string }

type refs struct {
	types      map[string]string           // chiave del tipo -> id
	states     map[string]map[string]state // tipo -> nome della fase -> id e categoria
	spaces     []string                    // spazi di delivery dei team (id), in ordine di team
	spaceKeys  []string
	teams      []string
	apps       []app
	sprints    [][]sprint // per spazio, in ordine di data
	reviewType []reviewType
	revTeams   []string
	plannedIn  string
	priorities []string // opzioni del campo priorita
	fields     map[string]string
}

type app struct{ id, name, team string }

type sprint struct {
	id         string
	start, end time.Time
}

type reviewType struct {
	id, team, template, name, outcome, label, polarity string
}

type request struct {
	id, title, state string
	created          time.Time
}

// seedReference crea team, spazi, applicazioni e sprint con i servizi dei moduli.
func seedReference(ctx context.Context, d *db.DB, x *ids) (*refs, error) {
	eng := engine.New()
	arc := architecture.Register(eng)
	wk := work.Register(eng)
	actor := engine.Actor{MemberID: x.admin, Permissions: []string{"*"}}
	r := &refs{types: map[string]string{}, states: map[string]map[string]state{}, fields: map[string]string{}}
	err := d.InTenant(ctx, x.tenant, db.TenantOpts{}, func(tx pgx.Tx) error {
		for i := 0; i < benchTeams; i++ {
			id, err := arc.CreateTeam(ctx, tx, actor, architecture.TeamInput{Name: fmt.Sprintf("Team %02d", i+1), LeadID: x.members[i]})
			if err != nil {
				return fmt.Errorf("team: %w", err)
			}
			space, err := work.EnsureTeamSpace(ctx, tx, actor, work.SpaceInput{TeamID: id, Key: fmt.Sprintf("T%02d", i+1)})
			if err != nil {
				return fmt.Errorf("spazio del team: %w", err)
			}
			r.teams, r.spaces, r.spaceKeys = append(r.teams, id), append(r.spaces, space), append(r.spaceKeys, fmt.Sprintf("T%02d", i+1))
		}
		crit := []string{"low", "medium", "high", "critical"}
		for i := 0; i < benchApps; i++ {
			name, code, c, team := fmt.Sprintf("Applicazione %02d", i+1), fmt.Sprintf("APP-%02d", i+1), crit[i%4], r.teams[i%benchTeams]
			a, err := arc.CreateApplication(ctx, tx, actor, architecture.ApplicationInput{Name: &name, Code: &code, Criticality: &c, TeamID: &team})
			if err != nil {
				return fmt.Errorf("applicazione: %w", err)
			}
			r.apps = append(r.apps, app{id: a.ID, name: name, team: team})
		}
		// Sprint di due settimane: un anno indietro e due in avanti; l'attivo è quello di oggi.
		now := time.Now().UTC().Truncate(24 * time.Hour)
		first := now.AddDate(0, 0, -7*52)
		for s, key := range r.spaceKeys {
			var list []sprint
			for k := 0; k < 28; k++ {
				start := first.AddDate(0, 0, 14*k)
				end := start.AddDate(0, 0, 13)
				title, from, to := fmt.Sprintf("Sprint %d", k+1), start.Format(time.DateOnly), end.Format(time.DateOnly)
				el, err := wk.CreateSprint(ctx, tx, actor, key, work.SprintInput{Title: &title, Start: &from, End: &to})
				if err != nil {
					return fmt.Errorf("sprint dello spazio %d: %w", s, err)
				}
				list = append(list, sprint{id: el.ID, start: start, end: end})
			}
			r.sprints = append(r.sprints, list)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r, loadRefs(ctx, d, x, r)
}

func loadRefs(ctx context.Context, d *db.DB, x *ids, r *refs) error {
	rows, err := d.Owner.Query(ctx, `select t.key, t.id, coalesce(o.name, ''), coalesce(o.id::text, ''), coalesce(o.category, '')
		from element_types t left join options o on o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id
		where t.tenant_id = $1`, x.tenant)
	if err != nil {
		return err
	}
	for rows.Next() {
		var key, id, name, sid, cat string
		if err := rows.Scan(&key, &id, &name, &sid, &cat); err != nil {
			return err
		}
		r.types[key] = id
		if r.states[key] == nil {
			r.states[key] = map[string]state{}
		}
		if name != "" {
			r.states[key][name] = state{sid, cat}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = d.Owner.Query(ctx, `select rt.id, rt.unit_id, q.id, rt.name, coalesce(rt.outcomes->0->>'key', ''),
		coalesce(rt.outcomes->0->>'label', ''), coalesce(rt.outcomes->0->>'polarity', 'positive')
		from review_types rt join questionnaire_templates q on q.tenant_id = rt.tenant_id and q.key = rt.template_key and q.status = 'published'
		where rt.tenant_id = $1 and not rt.archived order by rt.key`, x.tenant)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v reviewType
		if err := rows.Scan(&v.id, &v.team, &v.template, &v.name, &v.outcome, &v.label, &v.polarity); err != nil {
			return err
		}
		r.reviewType = append(r.reviewType, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(r.reviewType) == 0 {
		return fmt.Errorf("nessun tipo di valutazione: il tenant non ha il modulo valutazioni")
	}
	rows, err = d.Owner.Query(ctx, `select id from org_units u where tenant_id = $1 and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id) order by code, id`, x.tenant)
	if err != nil {
		return err
	}
	if r.revTeams, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return err
	}
	if err := d.Owner.QueryRow(ctx, "select id from relation_types where tenant_id = $1 and key = 'planned_in'", x.tenant).Scan(&r.plannedIn); err != nil {
		return fmt.Errorf("relazione planned_in: %w", err)
	}
	rows, err = d.Owner.Query(ctx, `select o.id from options o join field_defs f on f.tenant_id = o.tenant_id and f.option_set_id = o.option_set_id
		where o.tenant_id = $1 and f.key = $2 order by o.ordinal`, x.tenant, work.FieldPriority)
	if err != nil {
		return err
	}
	if r.priorities, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return err
	}
	rows, err = d.Owner.Query(ctx, "select key, id from field_defs where tenant_id = $1", x.tenant)
	if err != nil {
		return err
	}
	for rows.Next() {
		var k, id string
		if err := rows.Scan(&k, &id); err != nil {
			return err
		}
		r.fields[k] = id
	}
	return rows.Err()
}
