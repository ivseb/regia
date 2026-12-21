// Package sqlcpilot espone le query generate sul contratto comune del confronto.
package sqlcpilot

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/pilot/contract"
)

// Estimate conserva i valori nulli e lascia al chiamante la gestione di pgx.ErrNoRows.
func Estimate(ctx context.Context, tx pgx.Tx, id string) (contract.Estimate, error) {
	row, err := New(tx).ReadEstimate(ctx, id)
	return contract.Estimate{High: row.EstimateHighCents, Driver: row.Driver}, err
}

// Search riceve il testo già preparato per ILIKE. Un limite pari a zero restituisce tutte le righe.
func Search(ctx context.Context, tx pgx.Tx, q string, limit int, ids []string) ([]contract.Unit, error) {
	if ids == nil {
		ids = []string{} // La cardinalità di NULL escluderebbe tutte le righe.
	}
	rows, err := New(tx).SearchOrgUnits(ctx, SearchOrgUnitsParams{Term: &q, IDs: ids, MaxRows: limit})
	if err != nil {
		return nil, err
	}
	units := make([]contract.Unit, len(rows))
	for i, row := range rows {
		units[i] = contract.Unit(row)
	}
	return units, nil
}

// Visible usa il contesto di visibilità già impostato sulla transazione.
func Visible(ctx context.Context, tx pgx.Tx, ref string) (bool, error) {
	return New(tx).ElementRefVisible(ctx, &ref)
}
