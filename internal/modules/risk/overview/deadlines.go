package overview

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/modules/risk/providers"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
	"regia/internal/platform/telemetry"
)

// Scadenze del modulo, controllate da un job: contratti ICT in scadenza (preavviso del
// contratto più quello del tenant), revisioni e trattamenti dei rischi, accettazioni scadute
// (il rischio torna da valutare), notifiche normative vicine alla scadenza o scadute. Ogni
// avviso parte una volta sola.

// DeadlineReport conta gli avvisi di un giro del job.
type DeadlineReport struct {
	Contracts     int `json:"contracts"`
	Reviews       int `json:"reviews"`
	Treatments    int `json:"treatments"`
	Expired       int `json:"expired_acceptances"`
	Notifications int `json:"notifications"`
	Overdue       int `json:"overdue_notifications"`
}

func (r *DeadlineReport) add(o DeadlineReport) {
	r.Contracts += o.Contracts
	r.Reviews += o.Reviews
	r.Treatments += o.Treatments
	r.Expired += o.Expired
	r.Notifications += o.Notifications
	r.Overdue += o.Overdue
}

func (r DeadlineReport) total() int {
	return r.Contracts + r.Reviews + r.Treatments + r.Expired + r.Notifications + r.Overdue
}

// RunDeadlines esegue il job a intervalli finché ctx non è chiuso.
func (s *Service) RunDeadlines(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "risk_deadlines")
		rep, err := s.CheckDeadlines(ctx, d)
		finish(rep.total(), err)
		if err != nil {
			log.Warn("scadenze di rischi, contratti e notifiche", "error", err)
		} else if rep.total() > 0 {
			log.Info("scadenze di rischi, contratti e notifiche", "contracts", rep.Contracts, "reviews", rep.Reviews,
				"treatments", rep.Treatments, "expired_acceptances", rep.Expired, "notifications", rep.Notifications, "overdue_notifications", rep.Overdue)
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

// CheckDeadlines controlla le scadenze di tutti i tenant (l'elenco dei tenant passa dal ruolo
// di piattaforma, il resto gira sotto RLS).
func (s *Service) CheckDeadlines(ctx context.Context, d *db.DB) (DeadlineReport, error) {
	tenants, err := incidentsql.New(d.Owner).DeadlineTenants(ctx)
	if err != nil {
		return DeadlineReport{}, err
	}
	var total DeadlineReport
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			rep, err := s.CheckDeadlinesTenant(ctx, tx)
			total.add(rep)
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckDeadlinesTenant controlla le scadenze di un tenant.
func (s *Service) CheckDeadlinesTenant(ctx context.Context, tx pgx.Tx) (DeadlineReport, error) {
	if off, err := modules.AllOff(ctx, tx, modules.GRC); err != nil || off {
		return DeadlineReport{}, err
	}
	if ok, err := db.TryTenantJob(ctx, tx, "risk_deadlines"); err != nil || !ok {
		return DeadlineReport{}, err
	}
	var rep DeadlineReport
	st, err := providers.LoadSettings(ctx, tx)
	if err != nil {
		return rep, err
	}
	today := s.Today()
	sys := engine.Actor{Permissions: []string{rbac.ElementRead}}
	if rep.Contracts, err = s.contractDeadlines(ctx, tx, st, today); err != nil {
		return rep, err
	}
	if rep.Reviews, rep.Treatments, err = s.riskDeadlines(ctx, tx, sys, st, today); err != nil {
		return rep, err
	}
	if rep.Expired, err = s.expiredAcceptances(ctx, tx, sys, today); err != nil {
		return rep, err
	}
	rep.Notifications, rep.Overdue, err = s.notificationDeadlines(ctx, tx, sys, st)
	return rep, err
}

// contractDeadlines avvisa dei contratti in scadenza e ne conta gli avvisi.
func (s *Service) contractDeadlines(ctx context.Context, tx pgx.Tx, st *providers.Settings, today time.Time) (sent int, err error) {
	// selectContract è il testo condiviso con l'elenco dei contratti (providers.go): per questo resta testuale.
	rows, err := tx.Query(ctx, providers.SelectContract+` where c.end_date is not null and c.end_date >= $1 and c.expiry_notice_sent_at is null
		and c.end_date <= $1 + (coalesce(c.notice_days, 0) + $2) * interval '1 day' for update of c skip locked`, today, st.ContractNoticeDays)
	if err != nil {
		return 0, err
	}
	contracts, err := s.ScanContracts(ctx, tx, rows, st.ContractNoticeDays)
	if err != nil {
		return 0, err
	}
	for _, c := range contracts {
		if err := incidentsql.New(tx).MarkContractNoticed(ctx, c.ID); err != nil {
			return sent, err
		}
		if err := s.NotifyContract(ctx, tx, c); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// riskDeadlines avvisa delle revisioni e dei trattamenti dei rischi aperti in scadenza.
func (s *Service) riskDeadlines(ctx context.Context, tx pgx.Tx, sys engine.Actor, st *providers.Settings, today time.Time) (reviews, treatments int, err error) {
	q := incidentsql.New(tx)
	dues, err := q.RiskDues(ctx, incidentsql.RiskDuesParams{Today: today, Days: int32(st.ReviewNoticeDays)})
	if err != nil {
		return reviews, treatments, err
	}
	for _, d := range dues {
		treatment := d.Kind == "treatment"
		event := "risk_review_due"
		mark := q.MarkReviewNoticed
		if treatment {
			event, mark = "risk_treatment_due", q.MarkTreatmentNoticed
		}
		if err := mark(ctx, d.ID); err != nil {
			return reviews, treatments, err
		}
		// Il payload passa al servizio degli avvisi del rischio, che lo riceve come mappa.
		if err := s.NotifyRisk(ctx, tx, sys, d.ID, map[string]any{"event": event, "due": d.At.Format(time.DateOnly)}); err != nil {
			return reviews, treatments, err
		}
		if treatment {
			treatments++
		} else {
			reviews++
		}
	}
	return reviews, treatments, nil
}

// expiredAcceptances riporta da valutare i rischi la cui accettazione è scaduta.
func (s *Service) expiredAcceptances(ctx context.Context, tx pgx.Tx, sys engine.Actor, today time.Time) (done int, err error) {
	q := incidentsql.New(tx)
	expired, err := q.ExpiredAcceptances(ctx, today)
	if err != nil {
		return done, err
	}
	for _, id := range expired {
		el, err := s.Eng.Get(ctx, tx, core.Reader(""), id)
		if err != nil {
			return done, err
		}
		phase, err := s.PhaseFor(ctx, tx, el, core.ActionAcceptance, "reopened")
		if err != nil {
			return done, err
		}
		if phase == "" {
			if err := q.ExpireAcceptance(ctx, id); err != nil {
				return done, err
			}
		} else if _, err := s.Eng.Transition(ctx, tx, sys, id, phase, "Accettazione scaduta: il rischio va rivalutato", engine.TransitionOpts{System: true}); err != nil {
			return done, err
		}
		if err := s.NotifyRisk(ctx, tx, sys, id, map[string]any{"event": "risk_acceptance_expired", "due": today.Format(time.DateOnly)}); err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

// notificationDeadlines avvisa delle notifiche normative vicine alla scadenza e di quelle scadute.
func (s *Service) notificationDeadlines(ctx context.Context, tx pgx.Tx, sys engine.Actor, st *providers.Settings) (soon, overdue int, err error) {
	now := s.NowUTC()
	warn := now.Add(time.Duration(st.NotificationWarningHours) * time.Hour)
	rows, err := incidentsql.New(tx).DueNotifications(ctx, incidentsql.DueNotificationsParams{WarnBefore: &warn, Now: &now})
	if err != nil {
		return soon, overdue, err
	}
	notices, err := incidents.NotificationsFrom(rows, now)
	if err != nil {
		return soon, overdue, err
	}
	for _, n := range notices {
		late := n.DueAt.Before(now)
		event := "notification_due"
		if late {
			event = "notification_overdue"
		}
		// Una notifica già scaduta non riceve anche il preavviso.
		if err := incidentsql.New(tx).MarkNotificationReminded(ctx, incidentsql.MarkNotificationRemindedParams{ID: n.ID, Overdue: late}); err != nil {
			return soon, overdue, err
		}
		if err := s.NotifyIncident(ctx, tx, sys, n.IncidentID, incidents.DueNotice{Event: event, Scheme: n.SchemeName, Stage: n.StageName,
			Due: n.DueAt.In(rome).Format("02/01/2006 15:04")}); err != nil {
			return soon, overdue, err
		}
		if late {
			overdue++
		} else {
			soon++
		}
	}
	return soon, overdue, nil
}

// rome è il fuso degli orari nei testi delle notifiche (UTC se il sistema non lo conosce).
var rome = func() *time.Location {
	l, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		return time.UTC
	}
	return l
}()
