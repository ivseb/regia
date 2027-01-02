package gates

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// RunAutomaticGates apre a intervalli i cancelli senza firma già pronti, finché ctx non è chiuso. Serve ai progetti
// già in corso quando l'organizzazione sceglie «nessuna firma»: nessuna azione sul progetto lo farebbe scattare.
func (s *Service) RunAutomaticGates(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	run := func() {
		finish := telemetry.Job(ctx, "automatic_gates")
		n, err := s.CheckAutomaticGates(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("apertura dei cancelli senza firma", "errore", err)
		} else if n > 0 {
			log.Info("cancelli senza firma aperti", "numero", n)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// CheckAutomaticGates controlla tutte le organizzazioni e dice quanti cancelli ha aperto. Ogni progetto ha la sua
// transazione: uno che non si riesce a leggere non ferma gli altri.
func (s *Service) CheckAutomaticGates(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := itemssql.New(d.Owner).ActiveTenants(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, tenant := range tenants {
		var projects []string
		err := d.InTenant(ctx, tenant, db.TenantOpts{}, func(tx pgx.Tx) error {
			on, err := approval.HasAutomatic(ctx, tx, core.GatePolicyStage)
			if err != nil || !on {
				return err
			}
			projects, err = itemssql.New(tx).ProjectsWithClosedGates(ctx)
			return err
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, id := range projects {
			err := d.InTenant(ctx, tenant, db.TenantOpts{}, func(tx pgx.Tx) error {
				n, err := s.OpenReadyGates(ctx, tx, engine.Actor{}, id)
				total += n
				return err
			})
			if err != nil {
				errs = append(errs, err)
			}
		}
	}
	return total, errors.Join(errs...)
}
