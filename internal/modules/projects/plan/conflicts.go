package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/suppliersql"
)

// conflictsOf restituisce i conflitti dei work package dei progetti, senza limiti di visibilità.
func conflictsOf(ctx context.Context, tx pgx.Tx, projectIDs ...string) ([]core.Conflict, error) {
	rows, err := suppliersql.New(tx).Conflicts(ctx, projectIDs)
	if err != nil {
		return nil, err
	}
	out := make([]core.Conflict, 0, len(rows))
	for _, r := range rows {
		out = append(out, core.Conflict{ItemID: r.WElementID, ApplicationID: r.ApID, Application: r.Application,
			WorkPackage: &core.Ref{ID: r.OElementID, Key: r.Ref, Title: r.Title}, Project: &core.Ref{ID: r.OpID, Key: r.ProjectRef, Title: r.ProjectTitle},
			OtherID: r.OElementID, OwnerTeam: r.OwnerTeamID, Start: gates.DateStr(r.StartAt), End: gates.DateStr(r.DueAt)})
	}
	return out, nil
}

// loadConflicts mette i conflitti sui work package dei piani.
func loadConflicts(ctx context.Context, tx pgx.Tx, ps *plans) error {
	ps.workPackages(func(it *core.Item) { it.Conflicts = []core.Conflict{} })
	cs, err := conflictsOf(ctx, tx, ps.ids...)
	if err != nil {
		return err
	}
	for _, c := range cs {
		if it := ps.items[c.ItemID]; it != nil {
			it.Conflicts = append(it.Conflicts, c)
		}
	}
	return nil
}

// notifyConflicts avvisa il team owner dell'applicazione dei conflitti nuovi del progetto e
// dimentica quelli risolti, così un conflitto che si ripresenta si segnala di nuovo.
func (s *Service) notifyConflicts(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error {
	cs, err := conflictsOf(ctx, tx, projectID)
	if err != nil {
		return err
	}
	type pair struct{ a, b string }
	live := map[pair]bool{}
	for _, c := range cs {
		a, b := c.ItemID, c.OtherID
		if b < a {
			a, b = b, a
		}
		pr := pair{a, b}
		if live[pr] {
			continue
		}
		live[pr] = true
		tag, err := suppliersql.New(tx).AddConflict(ctx, suppliersql.AddConflictParams{WorkPackageA: a, WorkPackageB: b, ApplicationID: c.ApplicationID})
		if err != nil {
			return err
		}
		if tag == 0 || c.OwnerTeam == nil {
			continue
		}
		mine, err := suppliersql.New(tx).ProjectKey(ctx, projectID)
		if err != nil {
			return err
		}
		// Fine del periodo sovrapposto: la prima delle due fini.
		until, err := suppliersql.New(tx).ConflictEnd(ctx, suppliersql.ConflictEndParams{FirstID: c.ItemID, SecondID: c.OtherID})
		if err != nil {
			return err
		}
		members, err := suppliersql.New(tx).ConflictManagers(ctx, *c.OwnerTeam)
		if err != nil {
			return err
		}
		if len(members) == 0 {
			continue
		}
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindProject, ElementID: c.ApplicationID, ActorID: actor.MemberID, Members: members}, struct {
			Event       string `json:"event"`
			Project     string `json:"project"`
			Other       string `json:"other"`
			Application string `json:"application"`
			Until       string `json:"until"`
		}{"conflict", mine, c.Project.Key, c.Application, until}); err != nil {
			return err
		}
	}
	// Conflitti risolti: le coppie del progetto che non si sovrappongono più.
	rows, err := suppliersql.New(tx).RecordedConflicts(ctx, &projectID)
	if err != nil {
		return err
	}
	for _, pr := range rows {
		if live[pair{pr.WorkPackageA, pr.WorkPackageB}] {
			continue
		}
		if err := suppliersql.New(tx).RemoveConflict(ctx, suppliersql.RemoveConflictParams(pr)); err != nil {
			return err
		}
	}
	return nil
}
