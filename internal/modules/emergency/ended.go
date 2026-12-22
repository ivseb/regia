package emergency

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/emergency/internal/emergencysql"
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

// RemindEnded manda l'avviso di fine in tutte le organizzazioni (solo l'elenco passa dal ruolo di piattaforma).
func RemindEnded(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := emergencysql.New(d.Owner).TenantsWithEndedAccess(ctx)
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

// RemindEndedTenant avvisa, una volta per accesso, chi risponde dell'unità e chi amministra.
func RemindEndedTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	list, err := emergencysql.New(tx).EndedAccesses(ctx)
	if err != nil {
		return 0, err
	}
	for _, e := range list {
		to, err := reviewers(ctx, tx, e.OwnerUnit, e.MemberID)
		if err != nil {
			return 0, err
		}
		if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindAccess, to, reviewDueNotice{Event: "emergency_review_due",
			Member: e.Member, Target: e.Target, AccessID: e.ID}); err != nil {
			return 0, err
		}
		if err := emergencysql.New(tx).MarkReviewDueSent(ctx, e.ID); err != nil {
			return 0, err
		}
		if err := appendAudit(ctx, tx, engine.Actor{}, "emergency.review_due", "emergency_access", e.ID,
			reviewDueAudit{Reviewers: len(to)}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// reviewers sono chi risponde dell'unità del bersaglio e chi amministra, mai chi ha usato l'accesso.
func reviewers(ctx context.Context, tx pgx.Tx, ownerUnit, memberID string) ([]string, error) {
	return emergencysql.New(tx).Reviewers(ctx, emergencysql.ReviewersParams{OwnerUnit: ownerUnit, MemberID: memberID})
}
