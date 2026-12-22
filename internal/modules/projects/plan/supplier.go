package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
)

// loadSupplier aggiunge ai work package del fornitore SAL accettati, SAL da accettare e
// deliverable, per l'avanzamento (computeItemProgress) e le tabelle.
func loadSupplier(ctx context.Context, tx pgx.Tx, p *core.Plan) error {
	rows, err := suppliersql.New(tx).SupplierStats(ctx, p.Project.ID)
	if err != nil {
		return err
	}
	byID := make(map[string]suppliersql.SupplierStatsRow, len(rows))
	for _, row := range rows {
		byID[row.WElementID] = row
	}
	for i := range p.Items {
		it := &p.Items[i]
		row, ok := byID[it.ID]
		if !ok {
			continue
		}
		it.SupplierUpdates = row.SupplierUpdates
		it.ClaimsPending = int(row.Pending)
		it.Deliverables, it.DeliverablesAccepted = int(row.Deliverables), int(row.Accepted)
		it.ClaimProgress, err = ProgressFromClaims(row.Claims, row.ContractAmountCents)
		if err != nil {
			return err
		}
	}
	return nil
}
