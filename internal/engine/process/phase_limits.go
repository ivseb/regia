package process

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/internal/processsql"
	"regia/internal/engine/notify"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Un processo può dire per quanti giorni lavorativi un elemento resta al massimo in una fase (Phase.MaxDays).
// Superato il limite si avvisano, una volta per permanenza, i ruoli scelti (Phase.LateRoles): il passaggio non
// si forza e non si blocca niente.

// maxPhaseDays è il limite più lungo che si può scrivere: quattro anni di giorni lavorativi.
const maxPhaseDays = 1000

// PhaseStay conta i giorni lavorativi passati in una fase da quando l'elemento ci è entrato e quelli oltre il limite.
func PhaseStay(cal *calendar.Calendar, since, today time.Time, maxDays int) (days, late int) {
	days = cal.Late(since, today)
	if maxDays > 0 && days > maxDays {
		late = days - maxDays
	}
	return days, late
}

// RunPhaseLimits controlla i limiti di permanenza a intervalli, finché ctx non è chiuso.
func (s *Service) RunPhaseLimits(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "phase_limits")
		n, err := s.CheckPhaseLimits(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("limiti di permanenza nelle fasi", "error", err)
		} else if n > 0 {
			log.Info("elementi oltre il limite della loro fase", "count", n)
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

// CheckPhaseLimits fa il controllo in ogni organizzazione che ha scritto un limite. Solo l'elenco passa dal ruolo di piattaforma.
func (s *Service) CheckPhaseLimits(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := processsql.New(d.Owner).TenantsWithPhaseLimits(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.CheckPhaseLimitsTenant(ctx, tx, time.Now())
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

type phaseLimitNotice struct {
	Event string `json:"event"`
	Phase string `json:"phase"`
	Days  string `json:"days"`
	Limit string `json:"limit"`
}

// CheckPhaseLimitsTenant avvisa per gli elementi dell'organizzazione della transazione; restituisce quanti avvisi sono partiti.
func (s *Service) CheckPhaseLimitsTenant(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	q := processsql.New(tx)
	rows, err := q.ElementsInLimitedPhases(ctx)
	if err != nil || len(rows) == 0 {
		return 0, err
	}
	set, err := calendar.Load(ctx, tx)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, r := range rows {
		since, limit, phase := *r.Since, int(*r.MaxDays), *r.Phase // la query non li lascia mai vuoti
		days, late := PhaseStay(set.Default(), since, now, limit)
		if late == 0 {
			continue
		}
		holders, err := elementsql.New(tx).ListRoleHolders(ctx, elementsql.ListRoleHoldersParams{ElementID: r.ID, Roles: r.LateRoles})
		if err != nil {
			return sent, err
		}
		// Senza nessuno in quei ruoli l'avviso resta da mandare: lo riceverà chi sarà nominato.
		if len(holders) == 0 {
			continue
		}
		n := notify.Notice{Kind: notify.KindSLA, ElementID: r.ID}
		for _, h := range holders {
			if h.MemberID != nil {
				n.Members = append(n.Members, *h.MemberID)
			}
			if h.GroupID != nil {
				n.Groups = append(n.Groups, *h.GroupID)
			}
		}
		if _, err := notify.EmitPayload(ctx, tx, n, phaseLimitNotice{Event: "phase_limit", Phase: phase,
			Days: strconv.Itoa(days), Limit: strconv.Itoa(limit)}); err != nil {
			return sent, err
		}
		if err := q.MarkPhaseLimitNotified(ctx, processsql.MarkPhaseLimitNotifiedParams{ElementID: r.ID, PhaseSince: since}); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}
