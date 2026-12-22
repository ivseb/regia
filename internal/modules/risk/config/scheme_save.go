package config

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// upsertScheme scrive la riga dello schema; l'ordine viene dalla richiesta e deve entrare in un intero a 32 bit.
func upsertScheme(ctx context.Context, tx pgx.Tx, actor engine.Actor, sc Scheme, def []byte) (string, error) {
	ordinal, err := sqlval.Int32(sc.Ordinal)
	if err != nil {
		return "", err
	}
	return risksql.New(tx).UpsertScheme(ctx, risksql.UpsertSchemeParams{ID: db.NewID(), Key: sc.Key, Name: sc.Name, OutcomeName: sc.OutcomeName,
		Reference: sc.Reference, Description: sc.Description, Active: sc.Active, Ordinal: ordinal, Definition: def, UpdatedBy: core.OptionalTrim(actor.MemberID)})
}
