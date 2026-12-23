package core

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/modules"
	"regia/internal/platform/sqlval"
)

// Una sola riga per evidenza, anche quando copre più controlli.
func RegisterDeadlines() {
	deadlines.Register(deadlines.Source{Kind: deadlines.KindEvidence, Label: "Rinnovo evidenza", Modules: []string{modules.GRC}, Load: evidenceDeadlines})
}

func evidenceDeadlines(ctx context.Context, tx pgx.Tx, actor engine.Actor, today time.Time) ([]deadlines.Item, error) {
	if !CanRead(actor) {
		return nil, nil
	}
	rows, err := grcsql.New(tx).EvidenceDeadlines(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]deadlines.Item, 0, len(rows))
	for _, r := range rows {
		it := deadlines.DueItem(deadlines.KindEvidence, r.ID, sqlval.Deref(r.Ref), r.Title+" · "+r.Refs, *r.ValidUntil, today)
		if r.Owner != nil {
			it.Owner = *r.Owner
		}
		if r.OwnerID != nil {
			it.OwnerID = *r.OwnerID
		}
		out = append(out, it)
	}
	return out, nil
}
