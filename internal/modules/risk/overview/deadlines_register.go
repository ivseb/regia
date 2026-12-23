package overview

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/modules"
)

// deadlineRow è una riga di scadenza di rischio: i due elenchi (riesame e trattamento) hanno gli stessi campi.
type deadlineRow = incidentsql.RiskReviewDeadlinesRow

// RegisterDeadlines registra le fonti di scadenze del modulo.
func RegisterDeadlines() {
	for kind, label := range map[string]string{deadlines.KindReview: "Riesame del rischio", deadlines.KindTreatment: "Trattamento del rischio"} {
		deadlines.Register(deadlines.Source{Kind: kind, Label: label, Modules: []string{modules.GRC}, Load: func(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]deadlines.Item, error) {
			q := incidentsql.New(tx)
			role, member, all := core.RoleRiskOwner, incidents.OptionalMember(actor.MemberID), core.SeesAll(actor, core.RiskType)
			var rows []deadlineRow
			if kind == deadlines.KindTreatment {
				found, err := q.RiskTreatmentDeadlines(ctx, incidentsql.RiskTreatmentDeadlinesParams{OwnerRole: &role, SeesAll: all, Member: member})
				if err != nil {
					return nil, err
				}
				for _, r := range found {
					rows = append(rows, deadlineRow(r))
				}
			} else {
				var err error
				if rows, err = q.RiskReviewDeadlines(ctx, incidentsql.RiskReviewDeadlinesParams{OwnerRole: &role, SeesAll: all, Member: member}); err != nil {
					return nil, err
				}
			}
			items := make([]deadlines.Item, 0, len(rows))
			for _, r := range rows {
				it := deadlines.DueItem(kind, r.ID, r.Key, r.Title, *r.DueAt, today)
				if r.Owner != nil {
					it.Owner = *r.Owner
				}
				if r.OwnerID != nil {
					it.OwnerID = *r.OwnerID
				}
				items = append(items, it)
			}
			return items, nil
		}})
	}
}
