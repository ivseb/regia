package reorg

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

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
	rows, err := d.Owner.Query(ctx, `select distinct tenant_id::text from org_reorgs where status = 'scheduled' and effective_on <= current_date`)
	if err != nil {
		return 0, err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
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
	rows, err := tx.Query(ctx, `select id::text, to_char(effective_on, 'YYYY-MM-DD') from org_reorgs
		where status = 'scheduled' and effective_on <= current_date order by effective_on, created_at for update skip locked`)
	if err != nil {
		return 0, err
	}
	due, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Reorg, error) {
		var r Reorg
		err := row.Scan(&r.ID, &r.EffectiveOn)
		return r, err
	})
	if err != nil {
		return 0, err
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
