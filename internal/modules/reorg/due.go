package reorg

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/reorg/internal/reorgsql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// RunDue applica a ogni intervallo le riorganizzazioni programmate giunte alla data di efficacia.
func RunDue(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	run := func() {
		finish := telemetry.Job(ctx, "reorg")
		n, err := ApplyDue(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("riorganizzazioni programmate", "error", err)
		} else if n > 0 {
			log.Info("riorganizzazioni programmate", "applied", n)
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

// ApplyDue applica le riorganizzazioni scadute di tutte le organizzazioni (solo l'elenco passa dal ruolo di
// piattaforma). Una riorganizzazione che non si applica più (per esempio perché nel frattempo qualcuno ha
// spostato un'unità creando un ciclo) resta programmata e il giro lo segnala nel log a ogni passaggio.
func ApplyDue(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := reorgsql.New(d.Owner).DueTenants(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, t := range tenants {
		errs = append(errs, d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			k, err := applyDueTenant(ctx, tx)
			n += k
			return err
		}))
	}
	return n, errors.Join(errs...)
}

func applyDueTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := reorgsql.New(tx).DueReorgs(ctx)
	if err != nil {
		return 0, err
	}
	due := make([]Reorg, len(rows))
	for i, r := range rows {
		due[i] = Reorg{ID: r.ID, EffectiveOn: r.EffectiveOn}
	}
	n := 0
	for i := range due {
		if due[i].Moves, err = moves(ctx, tx, due[i].ID); err != nil {
			return n, err
		}
		if err := apply(ctx, tx, nil, &due[i]); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
