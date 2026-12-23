package plan

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// CrossDependency costruisce la dipendenza fra progetti della risposta dalla riga letta, valutando il ritardo alla data indicata.
func CrossDependency(r itemssql.DependenciesRow, now time.Time) core.CrossDep {
	d := core.CrossDep{
		ID: r.ID, ProjectID: r.ProjectID, ProviderID: r.ProviderID, ItemID: r.ItemID, MilestoneID: r.MilestoneID,
		Project:       &core.Ref{ID: r.ProjectID, Key: r.ProjectRef, Title: r.ProjectTitle},
		Milestone:     &core.Ref{ID: r.MilestoneID, Key: r.MilestoneRef, Title: r.MilestoneTitle},
		MilestoneOf:   &core.Ref{ID: r.ProviderID, Key: r.ProviderRef, Title: r.ProviderTitle},
		MilestoneDate: gates.DateStr(r.DueAt), MilestoneBase: gates.DateStr(r.BaselineDate), MilestoneState: r.MilestoneState,
		NeedBySet: gates.DateStr(r.NeedBy), Alerted: gates.DateStr(r.AlertedEnd), Note: r.Note,
	}
	if r.ItemID != nil && r.ItemRef != nil {
		d.Item = &core.Ref{ID: *r.ItemID, Key: *r.ItemRef, Title: sqlval.Deref(r.ItemTitle)}
	}
	d.NeedBy = d.NeedBySet
	if d.NeedBy == nil && d.Item != nil {
		d.NeedBy = gates.DateStr(r.StartAt)
	}
	d.LateDays = depLate(d.NeedBy, d.MilestoneDate, d.MilestoneState, now)
	return d
}

// depLate: giorni lavorativi oltre la data che serve. Una milestone raggiunta (o annullata) non è
// in ritardo; una non raggiunta con la data passata vale come prevista oggi.
func depLate(need, date *string, state string, now time.Time) int {
	if need == nil || state == "done" || state == "cancelled" {
		return 0
	}
	n := Parse(need)
	if n == nil {
		return 0
	}
	eff := now
	if d := Parse(date); d != nil && d.After(now) {
		eff = *d
	}
	if !eff.After(*n) {
		return 0
	}
	return calendar.Workdays(n.AddDate(0, 0, 1), eff)
}

// loadDeps mette sui piani le dipendenze verso altri progetti (External) e quelle che altri
// progetti hanno sulle sue milestone (Dependents).
func loadDeps(ctx context.Context, tx pgx.Tx, ps *plans) error {
	rows, err := itemssql.New(tx).Dependencies(ctx, itemssql.DependenciesParams{ProjectIds: ps.ids, Ordered: true})
	if err != nil {
		return err
	}
	now := Today()
	for _, row := range rows {
		// La stessa dipendenza sta nei due piani, se si caricano insieme: ognuno ha la sua copia, che i limiti di
		// visibilità possono cambiare.
		if p := ps.byID[row.ProjectID]; p != nil {
			p.External = append(p.External, CrossDependency(row, now))
		}
		if p := ps.byID[row.ProviderID]; p != nil && row.ProviderID != row.ProjectID {
			p.Dependents = append(p.Dependents, CrossDependency(row, now))
		}
	}
	return nil
}
