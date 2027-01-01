package reorg

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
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
// spostato un'unità creando un ciclo) resta programmata con il motivo e si riprova a ogni passaggio: se l'ostacolo
// viene tolto si applica da sola. Chi l'ha programmata lo sa una volta sola.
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
		due[i] = Reorg{ID: r.ID, Title: r.Title, EffectiveOn: r.EffectiveOn}
	}
	n := 0
	for i := range due {
		if due[i].Moves, err = moves(ctx, tx, due[i].ID); err != nil {
			return n, err
		}
		why, err := tryApply(ctx, tx, &due[i])
		if err != nil {
			return n, err
		}
		if why == nil {
			n++
			continue
		}
		if err := markFailed(ctx, tx, &due[i], why, rows[i].FailureCode == "", rows[i].ScheduledBy); err != nil {
			return n, err
		}
	}
	return n, nil
}

// tryApply applica la riorganizzazione dentro un punto di ripristino: se una regola la ferma, i suoi spostamenti si
// disfano e il motivo torna a chi chiama, senza fermare le altre. Un errore tecnico resta un errore.
func tryApply(ctx context.Context, tx pgx.Tx, r *Reorg) (*engine.ValidationError, error) {
	point, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	if err = apply(ctx, point, nil, r); err == nil {
		return nil, point.Commit(ctx)
	}
	if back := point.Rollback(ctx); back != nil {
		return nil, errors.Join(err, back)
	}
	var why *engine.ValidationError
	if errors.As(err, &why) {
		return why, nil
	}
	return nil, err
}

type failedNotice struct {
	Event  string `json:"event"`
	Title  string `json:"title"`
	Date   string `json:"date"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// markFailed conserva il motivo; al primo tentativo fallito lo scrive nel registro e avvisa chi l'ha programmata.
func markFailed(ctx context.Context, tx pgx.Tx, r *Reorg, why *engine.ValidationError, first bool, scheduledBy string) error {
	if err := reorgsql.New(tx).MarkReorgFailed(ctx, reorgsql.MarkReorgFailedParams{ID: r.ID, Code: why.Code, Detail: why.Msg}); err != nil {
		return err
	}
	if !first {
		return nil
	}
	if err := record(ctx, tx, nil, "org.reorg.fail", r.ID, failedPayload{Code: why.Code, Reason: why.Msg}); err != nil {
		return err
	}
	if scheduledBy == "" {
		return nil
	}
	_, err := notify.EmitDirectPayload(ctx, tx, notify.KindAccess, []string{scheduledBy},
		failedNotice{Event: "reorg_failed", Title: r.Title, Date: r.EffectiveOn, Code: why.Code, Detail: why.Msg})
	return err
}
