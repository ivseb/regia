package testmgmt

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// conditionNotice è il corpo della notifica di una riserva; i campi sono in ordine alfabetico
// di chiave JSON come le chiavi della mappa che sostituisce.
type conditionNotice struct {
	ID        string `json:"_condition"`
	Condition string `json:"condition"`
}

// La scadenza appartiene alla consegna anche dopo la chiusura del progetto.
// Dopo un fermo si invia il solo avviso ancora pertinente.
func CheckConditions(ctx context.Context, tx pgx.Tx, today time.Time) (int, error) {
	pending, err := testsql.New(tx).AdvanceConditionNotices(ctx, today)
	if err != nil {
		return 0, err
	}
	for _, r := range pending {
		if _, err = notify.EmitDirectPayload(ctx, tx, notify.KindProgram, r.People, conditionNotice{
			ID: r.ID, Condition: []string{"", "soon", "today", "late"}[r.NoticeLevel]}); err != nil {
			return 0, err
		}
	}
	return len(pending), nil
}

// RunConditionReminders sollecita le scadenze delle riserve di collaudo ogni intervallo, finché il contesto
// non termina. Un errore si registra nel log e il ciclo prosegue.
func RunConditionReminders(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	timer := time.NewTicker(interval)
	defer timer.Stop()
	for {
		finish := telemetry.Job(ctx, "condition_reminders")
		n, err := sendConditionReminders(ctx, d)
		finish(n, err)
		if err != nil && ctx.Err() == nil {
			log.Warn("Sollecito delle riserve di collaudo", "errore", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

func sendConditionReminders(ctx context.Context, d *db.DB) (int, error) {
	ids, err := testsql.New(d.Owner).ActiveTenantIDs(ctx)
	if err != nil {
		return 0, err
	}
	var problems []error
	total := 0
	for _, id := range ids {
		var n int
		err = d.InTenant(ctx, id, db.TenantOpts{}, func(tx pgx.Tx) error {
			today, err := testsql.New(tx).CurrentDate(ctx)
			if err != nil {
				return err
			}
			n, err = CheckConditions(ctx, tx, today)
			return err
		})
		if err != nil {
			problems = append(problems, err)
		} else {
			total += n
		}
	}
	return total, errors.Join(problems...)
}
