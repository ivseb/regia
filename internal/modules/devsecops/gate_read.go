package devsecops

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Letture senza permessi per i «quattro occhi» (docs/development/four-eyes.md): lo stato
// attuale della configurazione dei gate, per confrontarlo con una proposta. Non scrivono.

// GatePolicyOf è la politica di un ambiente (o di "*"); nil se non c'è.
func (s *Service) GatePolicyOf(ctx context.Context, tx pgx.Tx, env string) (*GatePolicy, error) {
	ps, err := loadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	env = strings.ToLower(strings.TrimSpace(env))
	for i := range ps {
		if ps[i].Environment == env {
			return &ps[i], nil
		}
	}
	return nil, nil
}

// ApproversOf sono gli approvatori degli override.
func (s *Service) ApproversOf(ctx context.Context, tx pgx.Tx) ([]GateApprover, error) {
	return loadApprovers(ctx, tx)
}

// EvidenceItemsOf è la mappatura delle evidenze in vigore.
func (s *Service) EvidenceItemsOf(ctx context.Context, tx pgx.Tx) ([]EvidenceMapItem, error) {
	c, err := s.evidenceConfig(ctx, tx)
	if err != nil {
		return nil, err
	}
	return c.Items, nil
}

// GateEnvironment è un ambiente con la sua politica di rilascio.
type GateEnvironment struct {
	ID, Environment string
}

// GateEnvironments elenca gli ambienti che hanno una politica di rilascio, per nome.
func GateEnvironments(ctx context.Context, tx pgx.Tx) ([]GateEnvironment, error) {
	rows, err := tx.Query(ctx, `select id::text, environment from gate_policies order by environment`)
	if err != nil {
		return nil, err
	}
	var out []GateEnvironment
	for rows.Next() {
		var g GateEnvironment
		if err := rows.Scan(&g.ID, &g.Environment); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, g)
	}
	rows.Close()
	return out, rows.Err()
}
