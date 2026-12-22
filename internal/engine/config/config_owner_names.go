package config

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/controlsql"
)

// CanProcessKey: l'attore configura il processo con questa chiave (booleano, senza errore di accesso).
func CanProcessKey(ctx context.Context, tx pgx.Tx, a core.Actor, key string) (bool, error) {
	return CanConfigure(ctx, tx, a, AreaProcesses, KindProcess, key)
}

// ConfigOwnerNames dà i nomi dei responsabili di un oggetto: quelli dell'oggetto e quelli
// dell'area intera (gruppi o persone). Vuoto se nessuno: allora decide l'amministratore.
func ConfigOwnerNames(ctx context.Context, tx pgx.Tx, area, kind, key string) ([]string, error) {
	// Stessa lettura di ConfigOwnerLabels: qui le voci vuote non si scartano.
	names, err := controlsql.New(tx).ConfigOwnerLabels(ctx, controlsql.ConfigOwnerLabelsParams{Area: area, Kind: kind, Key: key})
	if err != nil {
		return nil, err
	}
	if area == AreaReviews {
		imp, err := implicitLeads(ctx, tx, ConfigOwnerFilter{Area: area, Kind: kind, Key: key})
		if err != nil {
			return nil, err
		}
		for _, o := range imp {
			if o.Member != nil && !slices.Contains(names, *o.Member) {
				names = append(names, *o.Member)
			}
		}
	}
	if names == nil {
		names = []string{}
	}
	return names, nil
}
