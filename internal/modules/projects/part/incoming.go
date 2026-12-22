package part

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/modules/projects/plan"
	"regia/internal/modules/work"
	"regia/internal/platform/sqlval"
)

// «In arrivo dai progetti»: il team vede il lavoro che i progetti
// hanno pianificato su di lui nelle prossime settimane, prima che diventi lavoro sulla board. Sono i
// work package con il suo team e le attività di quei work package, aperti, di progetti aperti, con
// date che toccano la finestra. Il work package ancora da accettare è «proposto»; quello agile già
// accettato porta l'epic sulla board. Le voci che l'attore non legge non compaiono: si contano.

// IncomingItem è una voce pianificata sul team.
type IncomingItem struct {
	ID            string    `json:"id"`
	Key           string    `json:"key"`
	Title         string    `json:"title"`
	Kind          string    `json:"kind"` // work_package | plan_activity
	Project       core.Ref  `json:"project"`
	Phase         *string   `json:"phase"`
	WorkPackage   *core.Ref `json:"work_package"` // dell'attività
	Mode          *string   `json:"delivery_mode"`
	Team          string    `json:"team"`
	State         string    `json:"state"`
	StateCategory string    `json:"state_category"`
	Start         *string   `json:"start"`
	End           *string   `json:"end"`
	EffortDays    *float64  `json:"estimate_effort_days"`
	// Proposed: il work package aspetta che il team lo accetti (fase da fare).
	Proposed bool       `json:"proposed"`
	Epics    []core.Ref `json:"epics"`
}

// Incoming è la vista del team.
type Incoming struct {
	Teams []core.Ref     `json:"teams"`
	From  string         `json:"from"`
	To    string         `json:"to"`
	Weeks int            `json:"weeks"`
	Items []IncomingItem `json:"items"`
	// Restricted: voci pianificate sul team che l'attore non può leggere.
	Restricted int `json:"restricted"`
}

// IncomingInput sceglie il team (per id o per spazio di consegna) e la finestra in settimane.
type IncomingInput struct {
	Team  string
	Space string
	Weeks int
}

// visibleIncomingItem prepara una voce del lavoro in arrivo per chi guarda: false se la voce non è leggibile; i titoli di
// progetto, work package ed epic non leggibili vengono tolti.
func (s *Service) visibleIncomingItem(ctx context.Context, tx pgx.Tx, rd *core.Reader, q *suppliersql.Queries, r suppliersql.IncomingWorkRow) (IncomingItem, bool, error) {
	it := incomingItem(r)
	ok, err := rd.Can(ctx, tx, it.ID)
	if err != nil {
		return it, false, err
	}
	if !ok {
		return it, false, nil
	}
	if ok, err := rd.Can(ctx, tx, it.Project.ID); err != nil {
		return it, false, err
	} else if !ok {
		it.Project.Title = ""
	}
	if it.WorkPackage != nil {
		if ok, err := rd.Can(ctx, tx, it.WorkPackage.ID); err != nil {
			return it, false, err
		} else if !ok {
			it.WorkPackage.Title = ""
		}
	}
	if it.Kind == core.TypeWorkPackage && sqlval.Deref(it.Mode) == core.ModeAgile {
		ids, err := work.EpicsOfWorkPackage(ctx, tx, it.ID)
		if err != nil {
			return it, false, err
		}
		if len(ids) > 0 {
			epics, err := q.Epics(ctx, ids)
			if err != nil {
				return it, false, err
			}
			for _, e := range epics {
				if ok, err := rd.Can(ctx, tx, e.EID); err != nil {
					return it, false, err
				} else if ok {
					it.Epics = append(it.Epics, core.Ref{ID: e.EID, Key: e.Ref, Title: e.Title})
				}
			}
		}
	}
	return it, true, nil
}

// IncomingWork restituisce il lavoro dei progetti pianificato sul team nelle prossime settimane.
func (s *Service) IncomingWork(ctx context.Context, tx pgx.Tx, actor engine.Actor, in IncomingInput) (*Incoming, error) {
	if in.Team == "" && in.Space == "" {
		return nil, engine.Required("team", "indica il team o lo spazio del team")
	}
	if in.Weeks <= 0 {
		in.Weeks = 8
	}
	if in.Weeks > 52 {
		in.Weeks = 52
	}
	from := plan.Today()
	to := from.AddDate(0, 0, 7*in.Weeks)
	out := &Incoming{Teams: []core.Ref{}, Items: []IncomingItem{}, Weeks: in.Weeks, From: from.Format(time.DateOnly), To: to.Format(time.DateOnly)}
	q := suppliersql.New(tx)
	teams, err := q.Teams(ctx, suppliersql.TeamsParams{Team: &in.Team, Space: &in.Space})
	if err != nil {
		return nil, err
	}
	for _, team := range teams {
		out.Teams = append(out.Teams, core.Ref{ID: team.ID, Title: team.Name})
	}
	if len(out.Teams) == 0 {
		return out, nil
	}
	rows, err := q.IncomingWork(ctx, suppliersql.IncomingWorkParams{Team: &in.Team, Space: &in.Space, FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}
	rd := s.Reader(actor)
	for _, r := range rows {
		it, visible, err := s.visibleIncomingItem(ctx, tx, rd, q, r)
		if err != nil {
			return nil, err
		}
		if !visible {
			out.Restricted++
			continue
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

func incomingItem(r suppliersql.IncomingWorkRow) IncomingItem {
	it := IncomingItem{ID: r.IID, Key: r.Ref, Title: r.Title, Kind: r.Kind, Project: core.Ref{ID: r.PID, Key: r.ProjectRef, Title: r.ProjectTitle},
		Phase: r.Phase, Mode: &r.Mode, Team: r.Team, State: r.State, StateCategory: r.Category, Start: gates.DateStr(r.StartAt), End: gates.DateStr(r.DueAt),
		EffortDays: r.Effort, Proposed: r.Kind == core.TypeWorkPackage && r.Category == "todo", Epics: []core.Ref{}}
	if r.WorkPackageID != nil && r.PackageRef != nil {
		it.WorkPackage = &core.Ref{ID: *r.WorkPackageID, Key: *r.PackageRef, Title: sqlval.Deref(r.PackageTitle)}
	}
	return it
}
