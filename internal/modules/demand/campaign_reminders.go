package demand

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand/internal/planningsql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Solleciti delle scadenze della campagna, sul modello di report.RunReminders: a intervalli si elencano i tenant e
// in una transazione per tenant, per ogni campagna aperta, si guardano le scadenze con richieste ancora incomplete
// (in Bozza nella raccolta, senza stima nelle stime). Sette giorni e un giorno prima della scadenza il sollecito va
// a chi è stato invitato per quel gruppo e al demand management. È idempotente: una riga in
// demand_campaign_reminders per scadenza e anticipo, inserita con conflitto.

// RunReminders esegue il controllo a intervalli finché ctx non è chiuso.
func (c *Campaigns) RunReminders(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	run := func() {
		finish := telemetry.Job(ctx, "campaign_reminders")
		n, err := c.CheckReminders(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("solleciti delle campagne di demand", "errore", err)
		} else if n > 0 {
			log.Info("solleciti delle campagne di demand inviati", "numero", n)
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
func (c *Campaigns) CheckReminders(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := planningsql.New(d.Owner).ListTenants(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := c.CheckRemindersTenant(ctx, tx, day(time.Now().UTC()))
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckRemindersTenant fa il controllo nel tenant della transazione, con «oggi» indicato (le prove lo spostano);
// restituisce quanti solleciti sono partiti (uno per scadenza e anticipo).
func (c *Campaigns) CheckRemindersTenant(ctx context.Context, tx pgx.Tx, today string) (int, error) {
	open, err := openCampaigns(ctx, tx)
	if err != nil {
		return 0, err
	}
	q := planningsql.New(tx)
	td, err := time.Parse("2006-01-02", today)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, x := range open {
		reqs, err := c.requestsOf(ctx, tx, x)
		if err != nil {
			return sent, err
		}
		dls, err := c.deadlines(ctx, tx, x, reqs, map[string]string{}, today)
		if err != nil {
			return sent, err
		}
		for _, d := range dls {
			if d.Status != DeadlineUpcoming || d.Incomplete == 0 {
				continue
			}
			due, _ := time.Parse("2006-01-02", d.DueOn)
			left := int(due.Sub(td).Hours() / 24)
			var k int32
			switch {
			case left <= 1:
				k = 1
			case left <= 7:
				k = 7
			default:
				continue
			}
			who, err := c.reminderRecipients(ctx, tx, x, d)
			if err != nil {
				return sent, err
			}
			if len(who) == 0 {
				continue
			}
			if _, err := q.InsertReminder(ctx, planningsql.InsertReminderParams{
				DeadlineID: d.ID, DaysBefore: k, Recipients: int32(len(who)),
			}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					continue // già inviato
				}
				return sent, err
			}
			extra := map[string]any{"phase": d.PhaseLabel, "due": d.DueOn, "days_left": left, "incomplete": d.Incomplete}
			if d.GroupLabel != "" {
				extra["group"] = d.GroupLabel
			}
			if err := c.notify(ctx, tx, who, "campaign_reminder", x, extra); err != nil {
				return sent, err
			}
			if err := q.MarkReminded(ctx, planningsql.MarkRemindedParams{CampaignID: x.ID, Members: who}); err != nil {
				return sent, err
			}
			sent++
		}
	}
	return sent, nil
}

// reminderRecipients: gli invitati per il gruppo della scadenza (tutti, se la scadenza è per tutti), il demand
// management e chi ha creato la campagna.
func (c *Campaigns) reminderRecipients(ctx context.Context, tx pgx.Tx, x *Campaign, d Deadline) ([]string, error) {
	return planningsql.New(tx).ReminderRecipients(ctx, planningsql.ReminderRecipientsParams{
		CampaignID: x.ID, GroupValue: d.Group, GroupName: demandGroupName,
	})
}
