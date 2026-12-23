package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects/internal/suppliersql"
)

// loadSupplier aggiunge ai work package del fornitore SAL accettati, SAL da accettare e
// deliverable, per l'avanzamento (computeItemProgress) e le tabelle.
func loadSupplier(ctx context.Context, tx pgx.Tx, ps *plans) error {
	rows, err := suppliersql.New(tx).SupplierStats(ctx, ps.ids)
	if err != nil {
		return err
	}
	for _, row := range rows {
		it := ps.items[row.WElementID]
		if it == nil {
			continue
		}
		it.SupplierUpdates = row.SupplierUpdates
		it.ClaimsPending = int(row.Pending)
		it.Deliverables, it.DeliverablesAccepted = int(row.Deliverables), int(row.Accepted)
		if it.ClaimProgress, err = ProgressFromClaims(row.Claims, row.ContractAmountCents); err != nil {
			return err
		}
	}
	return nil
}
