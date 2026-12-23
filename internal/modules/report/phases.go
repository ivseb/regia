package report

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report/internal/portalsql"
	"regia/internal/modules/report/internal/reportsql"
)

// phasesRenamed aggiorna le fasi della richiesta usate da status report e portale quando una fase cambia nome.
func (s *Service) phasesRenamed(ctx context.Context, tx pgx.Tx, typeKey string, phases map[string]string) error {
	if typeKey != "business_request" {
		return nil
	}
	raw, err := json.Marshal(phases)
	if err != nil {
		return err
	}
	// Senza una riga valgono le fasi predefinite, che sono nomi anche loro.
	q := reportsql.New(tx)
	if err := q.EnsureReportSettings(ctx); err != nil {
		return err
	}
	if err := q.RemapReportPhases(ctx, raw); err != nil {
		return err
	}
	return portalsql.New(tx).RemapPhaseTexts(ctx, raw)
}
