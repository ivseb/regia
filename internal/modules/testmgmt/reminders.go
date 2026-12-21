package testmgmt

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// La scadenza appartiene alla consegna anche dopo la chiusura del progetto.
// Dopo un fermo si invia il solo avviso ancora pertinente.
func CheckConditions(ctx context.Context, tx pgx.Tx, today time.Time) (int, error) {
	rows, err := tx.Query(ctx, `with due as (
 select c.id,case when c.due_on<$1::date then 3 when c.due_on=$1::date then 2 else 1 end as level
 from acceptance_conditions c join test_sets s on s.id=c.cycle_id
 where c.closed_at is null and c.notice_level<3 and s.acceptance_status='signed'
 and exists(select from acceptance_targets t join acceptance_plans p on p.anchor_id=t.anchor_id
 where t.cycle_id=c.cycle_id and c.due_on<=$1::date+p.warning_days)
 ), advanced as (
 update acceptance_conditions c set notice_level=d.level from due d
 where c.id=d.id and c.notice_level<d.level and c.closed_at is null
 returning c.id,c.owner_id,c.verifier_id,c.cycle_id,c.notice_level
 )
 select a.id,a.notice_level,array(select distinct m.id::text from members m where m.status='active'
 and (m.access_until is null or m.access_until>now()) and
 (m.id in (a.owner_id,a.verifier_id) or (a.notice_level=3 and exists(
 select from acceptance_targets t join org_units w on w.id=t.program_id
 where t.cycle_id=a.cycle_id and w.manager_id=m.id and not w.archived
 and (w.expires_on is null or w.expires_on>=$1::date)))))
 from advanced a`, today)
	if err != nil {
		return 0, err
	}
	type reminder struct {
		id     string
		level  int
		people []string
	}
	pending, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reminder, error) {
		var r reminder
		err := row.Scan(&r.id, &r.level, &r.people)
		return r, err
	})
	if err != nil {
		return 0, err
	}
	for _, r := range pending {
		if _, err = notify.EmitDirect(ctx, tx, notify.KindProgram, r.people, map[string]any{"_condition": r.id, "condition": []string{"", "soon", "today", "late"}[r.level]}); err != nil {
			return 0, err
		}
	}
	return len(pending), nil
}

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
	rows, err := d.Owner.Query(ctx, "select id::text from tenants where status='active'")
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	var problems []error
	total := 0
	for _, id := range ids {
		var n int
		err = d.InTenant(ctx, id, db.TenantOpts{}, func(tx pgx.Tx) error {
			var today time.Time
			if err := tx.QueryRow(ctx, "select current_date").Scan(&today); err != nil {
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
