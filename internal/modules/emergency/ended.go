package emergency

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// RunEnded avvisa a ogni intervallo chi deve riesaminare un accesso d'emergenza finito e ancora aperto.
func RunEnded(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	run := func() {
		finish := telemetry.Job(ctx, "emergency_ended")
		n, err := RemindEnded(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("accessi d'emergenza da riesaminare", "error", err)
		} else if n > 0 {
			log.Info("accessi d'emergenza da riesaminare", "reminded", n)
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

// endedSQL: accessi finiti, con il riesame aperto, per cui l'avviso di fine non è ancora partito.
const endedSQL = `select x.id::text, m.display_name, x.target_label, coalesce(x.owner_unit_id::text, ''), x.member_id::text
	from emergency_accesses x join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
	where x.review_status = 'open' and x.ends_at <= now()
	  and x.review_due_sent_at is null
	order by x.ends_at for update of x skip locked`

// RemindEnded manda l'avviso di fine in tutte le organizzazioni (solo l'elenco passa dal ruolo di piattaforma).
func RemindEnded(ctx context.Context, d *db.DB) (int, error) {
	rows, err := d.Owner.Query(ctx, `select distinct tenant_id::text from emergency_accesses where review_status = 'open' and ends_at <= now() and review_due_sent_at is null`)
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
			k, err := RemindEndedTenant(ctx, tx)
			n += k
			return err
		}))
	}
	return n, errors.Join(errs...)
}

type ended struct{ id, member, target, ownerUnit, memberID string }

// RemindEndedTenant avvisa, una volta per accesso, chi risponde dell'unità e chi amministra.
func RemindEndedTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	rows, err := tx.Query(ctx, endedSQL)
	if err != nil {
		return 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ended, error) {
		var e ended
		err := r.Scan(&e.id, &e.member, &e.target, &e.ownerUnit, &e.memberID)
		return e, err
	})
	if err != nil {
		return 0, err
	}
	for _, e := range list {
		to, err := reviewers(ctx, tx, e.ownerUnit, e.memberID)
		if err != nil {
			return 0, err
		}
		if _, err := notify.EmitDirect(ctx, tx, notify.KindAccess, to, map[string]any{"event": "emergency_review_due",
			"member": e.member, "target": e.target, "access_id": e.id}); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `update emergency_accesses set review_due_sent_at = now() where id = $1`, e.id); err != nil {
			return 0, err
		}
		if err := appendAudit(ctx, tx, engine.Actor{}, "emergency.review_due", "emergency_access", e.id,
			map[string]any{"reviewers": len(to)}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// reviewers sono chi risponde dell'unità del bersaglio e chi amministra, mai chi ha usato l'accesso.
func reviewers(ctx context.Context, tx pgx.Tx, ownerUnit, memberID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select distinct m::text from (
			select unnest(unit_manager_chain(nullif($1, '')::uuid)) m
			union all select m.id from members m where m.status = 'active' and org_holds(m.id, 'tenant.admin')
		) x where m::text <> $2`, ownerUnit, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
