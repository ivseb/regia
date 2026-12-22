package process

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/sqlval"
)

// WriteState scrive la fase dell'elemento: la data di chiusura si fissa entrando in una fase finale
// (se non c'è già) e si azzera uscendone. È l'unica scrittura dello stato, per i passaggi e per le correzioni.
func WriteState(ctx context.Context, tx pgx.Tx, elementID string, target core.State, memberID string) error {
	resolved := target.Category == "done" || target.Category == "cancelled"
	return processsql.New(tx).WriteElementState(ctx, processsql.WriteElementStateParams{
		ID: elementID, StateID: target.ID, UpdatedBy: sqlval.OptionalString(memberID), Resolved: resolved})
}
