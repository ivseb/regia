package status

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/telemetry"
)

// Promemoria degli status report. Per ogni richiesta aperta in una delle fasi in cui il
// report è atteso (impostazioni del tenant), e che non è confluita in un progetto, e per ogni
// progetto in corso (il report passa sul progetto):
//   - alla prima volta nasce la periodicità, con la prima scadenza a un periodo da oggi;
//   - reminder_days giorni prima della scadenza parte un promemoria al project manager
//     (o, se manca, al demand manager), una volta sola per scadenza (reminded_for);
//   - l'invio del report sposta la scadenza al periodo successivo (Submit).

// RunReminders esegue il controllo a intervalli finché ctx non è chiuso.
func (s *Service) RunReminders(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	run := func() {
		finish := telemetry.Job(ctx, "report_reminders")
		n, err := s.CheckReminders(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("promemoria degli status report", "errore", err)
		} else if n > 0 {
			log.Info("promemoria degli status report inviati", "numero", n)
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

// CheckReminders controlla tutti i tenant. Solo l'elenco passa dal ruolo di piattaforma.
func (s *Service) CheckReminders(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := reportsql.New(d.Owner).TenantIDs(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.CheckRemindersTenant(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckRemindersTenant fa il controllo nel tenant della transazione; restituisce i promemoria inviati.
func (s *Service) CheckRemindersTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	if off, err := modules.AllOff(ctx, tx, modules.Demand, modules.Projects); err != nil || off {
		return 0, err
	}
	st, err := core.GetSettings(ctx, tx)
	if err != nil {
		return 0, err
	}
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return 0, err
	}
	// Richieste nelle fasi attese: chi non ha ancora la periodicità la riceve (se il
	// tenant non ha disattivato i report).
	q := reportsql.New(tx)
	if st.Frequency != "off" {
		first := core.AddPeriod(c.Today, st.Frequency)
		if err := q.ScheduleRequests(ctx, reportsql.ScheduleRequestsParams{First: first, RequestType: core.RequestType, Phases: st.Phases}); err != nil {
			return 0, err
		}
		// Progetti in corso: il report si fa sul progetto.
		if err := q.ScheduleProjects(ctx, reportsql.ScheduleProjectsParams{First: first, ProjectType: core.ProjectType}); err != nil {
			return 0, err
		}
	}
	list, err := q.DueSchedules(ctx, reportsql.DueSchedulesParams{RequestType: core.RequestType, Phases: st.Phases, ProjectType: core.ProjectType,
		Frequency: st.Frequency, ReminderDays: int32(st.ReminderDays), Today: c.Today})
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, it := range list {
		members, groups, err := projectManagers(ctx, tx, it.ElementID)
		if err != nil {
			return sent, err
		}
		event := "due"
		if it.NextDue.Before(c.Today) {
			event = "overdue"
		}
		if len(members)+len(groups) > 0 {
			if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReport, ElementID: it.ElementID, Members: members, Groups: groups},
				core.ReminderPayload{Event: event, Due: core.Day(*it.NextDue)}); err != nil {
				return sent, err
			}
			sent++
		}
		if err := q.MarkReminded(ctx, it.ElementID); err != nil {
			return sent, err
		}
	}
	return sent, nil
}

// projectManagers: i project manager della richiesta; se mancano, i demand manager.
func projectManagers(ctx context.Context, tx pgx.Tx, elementID string) (members, groups []string, err error) {
	q := reportsql.New(tx)
	for _, role := range []string{"project_manager", "demand_manager"} {
		rows, err := q.RoleHolders(ctx, reportsql.RoleHoldersParams{ElementID: elementID, RoleKey: role})
		if err != nil {
			return nil, nil, err
		}
		for _, r := range rows {
			if r.MemberID != nil {
				members = append(members, *r.MemberID)
			}
			if r.GroupID != nil {
				groups = append(groups, *r.GroupID)
			}
		}
		if len(members)+len(groups) > 0 {
			return members, groups, nil
		}
	}
	return nil, nil, nil
}
