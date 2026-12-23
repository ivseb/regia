package portfolio

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/portfolio/internal/portfoliosql"
)

// phasesRenamed aggiorna le fasi della richiesta escluse dalla graduatoria quando una fase cambia nome.
func (s *Service) phasesRenamed(ctx context.Context, tx pgx.Tx, typeKey string, phases map[string]string) error {
	if typeKey != "business_request" {
		return nil
	}
	raw, err := json.Marshal(phases)
	if err != nil {
		return err
	}
	return portfoliosql.New(tx).RemapExcludedPhases(ctx, raw)
}
