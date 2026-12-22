package vulns

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/platform/sqlval"
)

// Riservatezza delle applicazioni nelle letture dei rilievi: ciò che non passa da Where si filtra qui.

// readableFinding risponde engine.ErrNotFound se il rilievo appartiene a un'applicazione riservata
// che chi legge non vede: la scheda di un rilievo nascosto è come quella di uno che non c'è.
func readableFinding(ctx context.Context, tx pgx.Tx, v VulnItem) error {
	if _, hidden, err := hiddenFindings(ctx, tx, []VulnItem{v}); err != nil || len(hidden) > 0 {
		if err != nil {
			return err
		}
		return engine.ErrNotFound
	}
	return nil
}

// VisibleVulns toglie dall'elenco i rilievi di applicazioni riservate che chi legge non vede, per
// le letture che non passano da Where.
func VisibleVulns(ctx context.Context, tx pgx.Tx, items []VulnItem) ([]VulnItem, error) {
	kept, _, err := hiddenFindings(ctx, tx, items)
	return kept, err
}

func hiddenFindings(ctx context.Context, tx pgx.Tx, items []VulnItem) (kept, hidden []VulnItem, err error) {
	var apps, svcs []string
	for _, it := range items {
		apps = append(apps, sqlval.Deref(it.AppID))
		svcs = append(svcs, sqlval.Deref(it.ServiceID))
	}
	ha, err := core.HiddenApps(ctx, tx, apps)
	if err != nil {
		return nil, nil, err
	}
	hs, err := core.HiddenServices(ctx, tx, svcs)
	if err != nil {
		return nil, nil, err
	}
	kept = make([]VulnItem, 0, len(items))
	for _, it := range items {
		if ha[sqlval.Deref(it.AppID)] || hs[sqlval.Deref(it.ServiceID)] {
			hidden = append(hidden, it)
		} else {
			kept = append(kept, it)
		}
	}
	return kept, hidden, nil
}
