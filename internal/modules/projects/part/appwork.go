package part

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/sqlval"
)

// Applicazione e progetti nel tempo: la
// scheda dell'applicazione elenca i work package dei progetti che la toccano, con periodo, fase e
// team, e i conflitti (due progetti aperti sulla stessa applicazione nello stesso periodo, come per
// i componenti condivisi). Le voci che l'attore non legge restano con le date, senza titolo né team.

// AppWork è un work package che tocca l'applicazione.
type AppWork struct {
	ID            string    `json:"id"`
	WorkPackage   *core.Ref `json:"work_package"` // nil se non leggibile
	Project       *core.Ref `json:"project"`      // nil se non leggibile
	Phase         *string   `json:"phase"`
	Mode          *string   `json:"delivery_mode"`
	Team          *string   `json:"team"`
	Start         *string   `json:"start"`
	End           *string   `json:"end"`
	State         string    `json:"state"`
	StateCategory string    `json:"state_category"`
	// Open: il work package e il suo progetto sono aperti (contano per i conflitti).
	Open       bool `json:"open"`
	Restricted bool `json:"restricted,omitempty"`
	projectID  string
}

// AppConflict: due work package di progetti diversi sovrapposti sull'applicazione.
type AppConflict struct {
	A     string  `json:"a"` // id dei work package (a < b)
	B     string  `json:"b"`
	From  *string `json:"from"` // periodo sovrapposto
	Until *string `json:"until"`
}

// AppProjects è la parte «progetti» della scheda dell'applicazione.
type AppProjects struct {
	Application core.Ref      `json:"application"`
	Items       []AppWork     `json:"items"`
	Conflicts   []AppConflict `json:"conflicts"`
}

// ApplicationProjects restituisce i work package dei progetti sull'applicazione e i conflitti.
func (s *Service) ApplicationProjects(ctx context.Context, tx pgx.Tx, actor engine.Actor, appRef string) (*AppProjects, error) {
	app, err := s.Eng.Get(ctx, tx, actor, appRef)
	if err != nil {
		return nil, err
	}
	if app.TypeKey != "application" {
		return nil, engine.ErrNotFound
	}
	rows, err := projectsql.New(tx).ApplicationWork(ctx, &app.ID)
	if err != nil {
		return nil, err
	}
	items := make([]AppWork, 0, len(rows))
	for _, r := range rows {
		items = append(items, AppWork{ID: r.WElementID, projectID: r.WProjectID,
			WorkPackage: &core.Ref{ID: r.WElementID, Key: sqlval.Deref(r.Ref), Title: r.Title},
			Project:     &core.Ref{ID: r.WProjectID, Key: sqlval.Deref(r.ProjectRef), Title: r.ProjectTitle},
			State:       r.State, StateCategory: r.Category, Phase: r.Phase, Mode: &r.DeliveryMode, Team: r.Team,
			Start: gates.DateStr(r.StartAt), End: gates.DateStr(r.DueAt), Open: r.Category != "done" && r.ProjectCategory != "done"})
	}
	out := &AppProjects{Application: core.Ref{ID: app.ID, Key: app.Key, Title: app.Title}, Items: items, Conflicts: appConflicts(items)}
	rd := s.Reader(actor)
	for i := range out.Items {
		a := &out.Items[i]
		ok, err := rd.Can(ctx, tx, a.projectID)
		if err != nil {
			return nil, err
		}
		if !ok {
			a.Project, a.WorkPackage, a.Team, a.Phase, a.Restricted = nil, nil, nil, nil, true
			continue
		}
		if ok, err = rd.Can(ctx, tx, a.ID); err != nil {
			return nil, err
		} else if !ok {
			a.WorkPackage, a.Team, a.Restricted = nil, nil, true
		}
	}
	return out, nil
}

// appConflicts: coppie di work package aperti, con date, di progetti diversi, sovrapposti.
func appConflicts(items []AppWork) []AppConflict {
	out := []AppConflict{}
	for i := range items {
		a := &items[i]
		if !a.Open || a.Start == nil || a.End == nil {
			continue
		}
		for j := i + 1; j < len(items); j++ {
			b := &items[j]
			if !b.Open || b.Start == nil || b.End == nil || b.projectID == a.projectID {
				continue
			}
			if *a.Start > *b.End || *b.Start > *a.End {
				continue
			}
			from, until := a.Start, a.End
			if *b.Start > *from {
				from = b.Start
			}
			if *b.End < *until {
				until = b.End
			}
			x, y := a.ID, b.ID
			if y < x {
				x, y = y, x
			}
			out = append(out, AppConflict{A: x, B: y, From: from, Until: until})
		}
	}
	return out
}
