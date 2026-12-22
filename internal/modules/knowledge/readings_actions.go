package knowledge

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
)

// ConfirmReading registra «Ho letto e compreso» sulla versione richiesta dalla campagna.
func (s *Service) ConfirmReading(ctx context.Context, tx pgx.Tx, actor engine.Actor, campaignID string, version int) (*Readings, error) {
	c, err := loadCampaign(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	el, sp, k, err := s.loadPage(ctx, tx, actor, c.pageID, false)
	if err != nil {
		return nil, err
	}
	if actor.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	q := knowledgesql.New(tx)
	target, err := q.IsCampaignTarget(ctx, knowledgesql.IsCampaignTargetParams{CampaignID: c.id, MemberID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	if !target {
		return nil, engine.ErrForbidden
	}
	if c.status != campaignActive {
		return nil, engine.InvalidCode("validation.knowledge.campaign_closed", "campaign", "la campagna è chiusa")
	}
	if version != c.version {
		return nil, engine.InvalidParams("validation.knowledge.reading_version_stale", "version", map[string]any{"version": c.version}, "la versione da leggere è la %d: ricarica la pagina", c.version)
	}
	created, err := q.ConfirmReading(ctx, knowledgesql.ConfirmReadingParams{CampaignID: c.id, MemberID: actor.MemberID, Version: int32(c.version)})
	if err != nil {
		return nil, err
	}
	if created > 0 {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.confirm", EntityType: TypePage, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			CampaignID string `json:"campaign_id"`
			Version    int    `json:"version"`
		}{c.id, c.version}); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "page", "reading_confirmed", readingActivity{c.name, c.version}, nil); err != nil {
			return nil, err
		}
	}
	return s.readingsView(ctx, tx, actor, el, sp, k)
}

// pendingOf: persone del pubblico che non hanno ancora confermato la versione da leggere.
func pendingOf(ctx context.Context, tx pgx.Tx, campaignID string, version int) ([]string, error) {
	return knowledgesql.New(tx).PendingReaders(ctx, knowledgesql.PendingReadersParams{CampaignID: campaignID, Version: int32(version)})
}

// RemindReading sollecita subito chi non ha ancora confermato (al più ogni 12 ore).
func (s *Service) RemindReading(ctx context.Context, tx pgx.Tx, actor engine.Actor, campaignID string) (*Readings, error) {
	c, err := loadCampaign(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	el, sp, k, err := s.loadPage(ctx, tx, actor, c.pageID, false)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canManageReadings(ctx, tx, actor, el, sp); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	if c.status != campaignActive {
		return nil, engine.InvalidCode("validation.knowledge.campaign_closed", "campaign", "la campagna è chiusa")
	}
	q := knowledgesql.New(tx)
	last, err := q.LastManualReminder(ctx, c.id)
	if err != nil {
		return nil, err
	}
	if last != nil && time.Since(*last) < manualRemindGap {
		return nil, engine.InvalidParams("validation.knowledge.reminder_too_soon", "campaign", map[string]any{"time": last.Local().Format("15:04")}, "hai già sollecitato alle %s: riprova più tardi", last.Local().Format("15:04"))
	}
	pending, err := pendingOf(ctx, tx, c.id, c.version)
	if err != nil {
		return nil, err
	}
	if err := q.MarkManualReminder(ctx, c.id); err != nil {
		return nil, err
	}
	if err := emitReading(ctx, tx, el.ID, actor.MemberID, pending, "reading_reminder", c.name, c.version, dueText(c.due)); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.remind", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		CampaignID string `json:"campaign_id"`
		People     int    `json:"people"`
	}{c.id, len(pending)}); err != nil {
		return nil, err
	}
	return s.readingsView(ctx, tx, actor, el, sp, k)
}

// ReadingCSV è l'esportazione per l'audit: una riga per persona, con la conferma sulla
// versione richiesta e le conferme di versioni precedenti.
func (s *Service) ReadingCSV(ctx context.Context, tx pgx.Tx, actor engine.Actor, campaignID string) (string, []byte, error) {
	c, err := loadCampaign(ctx, tx, campaignID)
	if err != nil {
		return "", nil, err
	}
	el, sp, _, err := s.loadPage(ctx, tx, actor, c.pageID, false)
	if err != nil {
		return "", nil, err
	}
	if ok, err := s.canManageReadings(ctx, tx, actor, el, sp); err != nil {
		return "", nil, err
	} else if !ok {
		return "", nil, engine.ErrForbidden
	}
	rows, err := knowledgesql.New(tx).ReadingExportRows(ctx, knowledgesql.ReadingExportRowsParams{CampaignID: c.id, Version: int32(c.version)})
	if err != nil {
		return "", nil, err
	}
	var b bytes.Buffer
	b.WriteString("\xEF\xBB\xBF")
	w := csv.NewWriter(&b)
	w.Comma = ';'
	due := dueText(c.due)
	_ = w.Write([]string{"documento", "titolo", "campagna", "versione da leggere", "scadenza", "persona", "email", "stato", "confermata il (UTC)", "conferme di altre versioni"})
	late := c.due != nil && c.due.Before(time.Now().Truncate(24*time.Hour))
	for _, r := range rows {
		state, when := "da confermare", ""
		switch {
		case r.ConfirmedAt != nil:
			state, when = "confermata", r.ConfirmedAt.UTC().Format("2006-01-02 15:04")
		case late && c.status == campaignActive:
			state = "in ritardo"
		}
		_ = w.Write([]string{csvCell(el.Key), csvCell(el.Title), csvCell(c.name), strconv.Itoa(c.version), due, csvCell(r.Name), csvCell(r.Email), state, when, csvCell(r.Others)})
	}
	w.Flush()
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.reading.export", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		CampaignID string `json:"campaign_id"`
	}{c.id}); err != nil {
		return "", nil, err
	}
	return "letture-" + el.Key + "-v" + strconv.Itoa(c.version) + "-" + time.Now().Format(time.DateOnly) + ".csv", b.Bytes(), nil
}

// csvCell neutralizza le formule: un testo che inizia con = + - @ si aprirebbe come calcolo.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// reopenCampaigns: una nuova versione approvata riapre le campagne che lo prevedono, sulla
// versione nuova e con una scadenza nuova; chi doveva leggere ne è avvisato.
func (s *Service) reopenCampaigns(ctx context.Context, tx pgx.Tx, pageID, spaceID, actorID string, version int) error {
	list, err := knowledgesql.New(tx).ReopenCampaigns(ctx, knowledgesql.ReopenCampaignsParams{PageID: pageID, Version: int32(version)})
	if err != nil {
		return err
	}
	for _, r := range list {
		if _, err := syncTargets(ctx, tx, r.ID, spaceID); err != nil {
			return err
		}
		people, err := pendingOf(ctx, tx, r.ID, version)
		if err != nil {
			return err
		}
		if err := emitReading(ctx, tx, pageID, actorID, people, "reading_reopened", r.Name, version, dueText(r.DueDate)); err != nil {
			return err
		}
	}
	return nil
}

// facts: «missing_readings» è il numero di persone che devono ancora confermare in tutte le
// campagne attive della pagina; si può usare nelle condizioni del processo (per esempio per
// non rendere obsoleto un documento finché qualcuno non l'ha letto).
func (s *Service) facts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	// «titolo»: il nome del documento, per le condizioni di «Chi approva».
	f.Set("title", el.Title)
	n, err := knowledgesql.New(tx).MissingReadings(ctx, el.ID)
	if err != nil {
		return err
	}
	f.Set("missing_readings", float64(n))
	return nil
}

// checkReadingReminders manda i promemoria delle campagne del tenant: prima della scadenza
// (una volta per scadenza) e, a campagna scaduta, ogni settimana, a chi non ha confermato; a
// chi l'ha aperta arriva il riepilogo dei ritardi.
func (s *Service) checkReadingReminders(ctx context.Context, tx pgx.Tx) (int, error) {
	q := knowledgesql.New(tx)
	list, err := q.DueCampaigns(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for _, d := range list {
		if _, err := syncTargets(ctx, tx, d.ID, d.SpaceID); err != nil {
			return sent, err
		}
		pending, err := pendingOf(ctx, tx, d.ID, int(d.Version))
		if err != nil {
			return sent, err
		}
		if len(pending) == 0 {
			continue
		}
		switch {
		case !d.Late && (d.RemindedFor == nil || !d.RemindedFor.Equal(d.DueDate)):
			if err := emitReading(ctx, tx, d.PageID, "", pending, "reading_reminder", d.Name, int(d.Version), d.DueDate.Format(time.DateOnly)); err != nil {
				return sent, err
			}
			if err := q.MarkReminderSent(ctx, d.ID); err != nil {
				return sent, err
			}
			sent++
		case d.Late && (d.OverdueRemindedOn == nil || today.Sub(*d.OverdueRemindedOn) >= overdueEvery*24*time.Hour):
			if err := remindOverdue(ctx, tx, d, pending); err != nil {
				return sent, err
			}
			if err := q.MarkOverdueReminded(ctx, d.ID); err != nil {
				return sent, err
			}
			sent++
		}
	}
	return sent, nil
}

// remindOverdue sollecita chi non ha confermato una campagna scaduta e manda il riepilogo a chi l'ha aperta.
func remindOverdue(ctx context.Context, tx pgx.Tx, d knowledgesql.DueCampaignsRow, pending []string) error {
	due := d.DueDate.Format(time.DateOnly)
	if err := emitReading(ctx, tx, d.PageID, "", pending, "reading_overdue", d.Name, int(d.Version), due); err != nil {
		return err
	}
	if d.Creator == "" {
		return nil
	}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindDocument, ElementID: d.PageID, Members: []string{d.Creator}}, struct {
		Event   string `json:"event"`
		Version int32  `json:"version"`
		Name    string `json:"name"`
		Due     string `json:"due"`
		Missing int    `json:"missing"`
	}{"reading_overdue_summary", d.Version, d.Name, due, len(pending)})
	return err
}
