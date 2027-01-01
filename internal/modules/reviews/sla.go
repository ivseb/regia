package reviews

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/reviews/internal/reviewsql"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/telemetry"
)

// Lo SLA di una valutazione corre in giorni lavorativi dall'invio al team, è sospeso
// durante i chiarimenti e si ferma all'esito. Il job, nel processo, manda:
//   - il sollecito al team reminder_days giorni lavorativi prima della scadenza;
//   - l'avviso di ritardo al team e a chi compila il primo giorno dopo la scadenza;
//   - l'escalation al responsabile dopo escalation_days giorni lavorativi di ritardo;
//   - l'avviso agli altri ruoli scelti sul tipo (watch_roles) dopo watch_days giorni di ritardo.
// Chi compila ha il suo termine (compile_days), con gli stessi avvisi: sla_compile.go.
// Ogni avviso parte una volta sola (reminded_at, overdue_notified_at, escalated_at, watched_at).

// SLAReport conta gli avvisi mandati da un giro del job.
type SLAReport struct {
	Reminders   int `json:"reminders"`
	Overdue     int `json:"overdue"`
	Escalations int `json:"escalations"`
}

// RunSLA esegue il job a intervalli finché ctx non è chiuso.
func (s *Service) RunSLA(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "review_sla")
		rep, err := s.CheckSLA(ctx, d)
		finish(rep.Reminders+rep.Overdue+rep.Escalations, err)
		if err != nil {
			log.Warn("controllo degli SLA delle valutazioni", "errore", err)
		} else if rep.Reminders+rep.Overdue+rep.Escalations > 0 {
			log.Info("avvisi di SLA delle valutazioni", "solleciti", rep.Reminders, "ritardi", rep.Overdue, "escalation", rep.Escalations)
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

// CheckSLA controlla le valutazioni con lo SLA in corso in tutti i tenant.
func (s *Service) CheckSLA(ctx context.Context, d *db.DB) (SLAReport, error) {
	// Solo l'elenco dei tenant passa dal ruolo di piattaforma; il resto gira sotto RLS.
	tenants, err := reviewsql.New(d.Owner).SLATenants(ctx)
	if err != nil {
		return SLAReport{}, err
	}
	var total SLAReport
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			rep, err := s.CheckSLATenant(ctx, tx)
			total.Reminders += rep.Reminders
			total.Overdue += rep.Overdue
			total.Escalations += rep.Escalations
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckSLATenant fa il controllo nel tenant della transazione.
func (s *Service) CheckSLATenant(ctx context.Context, tx pgx.Tx) (SLAReport, error) {
	if off, err := modules.AllOff(ctx, tx, modules.Demand, modules.Projects); err != nil || off {
		return SLAReport{}, err
	}
	var rep SLAReport
	rows, err := reviewsql.New(tx).ReviewsForSLA(ctx)
	if err != nil {
		return rep, err
	}
	var list []*reviewRow
	for _, x := range rows {
		r, err := reviewRowOf(reviewsql.ReviewByIDRow(x))
		if err != nil {
			return rep, err
		}
		list = append(list, r)
	}
	q := reviewsql.New(tx)
	today := s.today()
	cal := orgCal(ctx, tx)
	for _, r := range list {
		if err := checkReviewSLA(ctx, tx, q, cal, today, r, &rep); err != nil {
			return rep, err
		}
	}
	return rep, checkCompilers(ctx, tx, q, cal, today, &rep)
}

// checkReviewSLA manda il sollecito, l'avviso di ritardo o l'escalation che spettano a una valutazione, una volta sola ciascuno, e li conta nel rapporto.
func checkReviewSLA(ctx context.Context, tx pgx.Tx, q *reviewsql.Queries, cal *calendar.Calendar, today time.Time, r *reviewRow, rep *SLAReport) error {
	due := *r.DueOn
	late := cal.Late(due, today)
	dueStr := due.Format(time.DateOnly)
	base := slaPayload{Team: r.Team, Due: dueStr}
	team, err := unitMembers(ctx, tx, r.UnitID)
	if err != nil {
		return err
	}
	if r.UnitID == "" {
		// Nessuno la esamina ancora: lo sa chi amministra.
		if team, err = q.DisputeAdmins(ctx); err != nil {
			return err
		}
	}
	switch {
	case late == 0 && r.RemindedAt == nil && !cal.AddWorkdays(today, r.ReminderDays).Before(due):
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindSLA, ElementID: r.ID, Members: team},
			base.withEvent("reminder")); err != nil {
			return err
		}
		if err := q.MarkReminded(ctx, r.ID); err != nil {
			return err
		}
		rep.Reminders++
	case late > 0 && r.OverdueNotifiedAt == nil:
		// Al team e a chi segue la valutazione (chi compila, il responsabile).
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindSLA, ElementID: r.ID, Members: team, Followers: true},
			base.withEvent("overdue")); err != nil {
			return err
		}
		if err := q.MarkOverdueNotified(ctx, r.ID); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, r.ID, "", "sla", "overdue", base, nil); err != nil {
			return err
		}
		rep.Overdue++
	}
	if late > 0 && r.EscalationDays != nil && late >= *r.EscalationDays && r.EscalatedAt == nil {
		if r.LeadID != nil {
			if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindSLA, ElementID: r.ID, Members: []string{*r.LeadID}},
				base.withEvent("escalation").withLateDays(late)); err != nil {
				return err
			}
		}
		if err := q.MarkEscalated(ctx, r.ID); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, r.ID, "", "sla", "escalation", base.withLateDays(late), nil); err != nil {
			return err
		}
		rep.Escalations++
	}
	return notifyWatchers(ctx, tx, q, r.ID, late, base, rep)
}

// slaPayload è il contenuto degli avvisi e delle voci di storia dello SLA: Event e LateDays
// compaiono solo dove servono.
type slaPayload struct {
	Team     string `json:"team"`
	Due      string `json:"due"`
	Event    string `json:"event,omitempty"`
	LateDays string `json:"late_days,omitempty"`
}

func (p slaPayload) withEvent(event string) slaPayload {
	p.Event = event
	return p
}

func (p slaPayload) withLateDays(days int) slaPayload {
	p.LateDays = strconv.Itoa(days)
	return p
}
