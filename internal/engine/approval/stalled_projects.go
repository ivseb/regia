package approval

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/platform/sqlval"
)

// «I tuoi progetti fermi»: le approvazioni aperte sul progetto di cui sono
// project manager (o sul suo work package) che aspettano qualcun altro: quale cancello o richiesta, da
// quando e chi deve decidere. Non entrano nel totale di «Da fare» (non è lavoro mio) e non ripetono né le
// approvazioni chieste da me («In attesa di altri») né quelle che devo decidere io (le «Decisioni»).

// StalledItem è un'approvazione ferma su un progetto del project manager.
type StalledItem struct {
	WaitingItem
	ProjectKey   string `json:"project_key"`
	ProjectTitle string `json:"project_title"`
}

// StalledProjects elenca le approvazioni aperte sui progetti attivi di cui il membro è project manager,
// dalla più vecchia.
func (s *Service) StalledProjects(ctx context.Context, tx pgx.Tx, memberID string) ([]StalledItem, error) {
	if memberID == "" {
		return nil, nil
	}
	rows, err := policysql.New(tx).StalledProjectRequests(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]StalledItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, StalledItem{
			WaitingItem: WaitingItem{RequestID: r.RequestID, ElementID: r.ElementID, ElementKey: sqlval.Deref(r.ElementKey), Title: r.Title,
				Stage: r.Stage, Subject: r.Subject, Since: r.RequestedAt, DueAt: r.DueAt, RemindedAt: r.RemindedAt},
			ProjectKey: sqlval.Deref(r.ProjectKey), ProjectTitle: r.ProjectTitle})
	}
	kept := out[:0]
	for _, x := range out {
		members, groups, bodies, err := activeAssignees(ctx, tx, x.RequestID)
		if err != nil {
			return nil, err
		}
		if slices.Contains(members, memberID) {
			continue // la decido io: sta in «Decisioni»
		}
		if x.Who, err = deciderNames(ctx, tx, members, groups, bodies); err != nil {
			return nil, err
		}
		kept = append(kept, x)
	}
	return kept, nil
}
