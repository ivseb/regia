package sendback

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/sendback/internal/sendbacksql"
)

// phasesRenamed aggiorna le fasi della richiesta in cui tornano i progetti da ridecidere quando una fase cambia nome.
func (s *Service) phasesRenamed(ctx context.Context, tx pgx.Tx, typeKey string, phases map[string]string) error {
	if typeKey != "business_request" {
		return nil
	}
	raw, err := json.Marshal(phases)
	if err != nil {
		return err
	}
	q := sendbacksql.New(tx)
	if err := q.RemapReturnPhase(ctx, raw); err != nil {
		return err
	}
	return q.RemapOpenReturns(ctx, raw)
}
