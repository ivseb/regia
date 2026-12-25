package governance

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/telemetry"
)

// Le finestre dell'agenda prenotabile: una finestra è una seduta pianificata dell'organo con
// una capienza (meetings.capacity). Pubblicarle vuol dire crearne una per settimana, sullo stesso giorno e
// alla stessa ora; ripubblicare le stesse date non duplica niente.

// SlotsInput pubblica finestre ricorrenti.
type SlotsInput struct {
	From     string `json:"from"`     // primo giorno da cui cercare (AAAA-MM-GG)
	Weeks    int    `json:"weeks"`    // quante settimane (1-52)
	Weekday  int    `json:"weekday"`  // 1 lunedì … 7 domenica
	Time     string `json:"time"`     // ora di inizio, HH:MM, nel fuso dell'organizzazione
	Duration int    `json:"duration"` // minuti della finestra intera
	Capacity int    `json:"capacity"` // quante iniziative ci stanno
	Location string `json:"location"`
	Link     string `json:"link"`
	// Preview: non scrive niente, dice solo quali date verrebbero e quali cadono in un giorno di festa.
	Preview bool `json:"preview"`
	// SkipHolidays: salta le date che cadono in un giorno di festa o di chiusura del calendario dell'organizzazione.
	SkipHolidays bool `json:"skip_holidays"`
}

// Holiday è una data di una pubblicazione che cade in un giorno non lavorativo (festa, patrono, chiusura).
type Holiday struct {
	Date string `json:"date"`
	Name string `json:"name"`
}

// SlotBooker è chi ha prenotato una finestra (lo vede chi gestisce l'organo).
type SlotBooker struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	By    string `json:"by"`
}

// Slot è una finestra con i posti.
type Slot struct {
	MeetingID       string    `json:"meeting_id"`
	BodyID          string    `json:"body_id"`
	Body            string    `json:"body"`
	ScheduledAt     time.Time `json:"scheduled_at"`
	DurationMinutes *int      `json:"duration_minutes"`
	Capacity        int       `json:"capacity"`
	Booked          int       `json:"booked"`
	Free            int       `json:"free"`
	SlotMinutes     int       `json:"slot_minutes"`
	Location        string    `json:"location"`
	Link            string    `json:"link"`
	Status          string    `json:"status"`
	// Open: si può ancora prenotare (futura, non annullata, con posti liberi).
	Open bool `json:"open"`
	// Bookers: chi ha prenotato, per chi gestisce l'organo (serve a dire chi è toccato da un annullamento o uno spostamento).
	Bookers []SlotBooker `json:"bookers,omitempty"`
}

// SlotsResult è l'esito della pubblicazione: le finestre nuove e quante c'erano già.
type SlotsResult struct {
	Created  []Slot `json:"created"`
	Existing int    `json:"existing"`
	// Dates: con Preview, le date che verrebbero create. Holidays: quelle che cadono in un giorno di festa
	// (con SkipHolidays sono state saltate, Skipped le conta).
	Dates    []string  `json:"dates,omitempty"`
	Holidays []Holiday `json:"holidays"`
	Skipped  int       `json:"skipped"`
}

// SlotList sono le finestre di uno o di tutti gli organi prenotabili.
type SlotList struct {
	Items  []Slot      `json:"items"`
	Bodies []SlotsBody `json:"bodies"`
}

// SlotsBody è un organo prenotabile.
type SlotsBody struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	SlotMinutes int    `json:"slot_minutes"`
	OutcomeDays int    `json:"outcome_days"`
	CanManage   bool   `json:"can_manage"`
}

// PublishSlots crea le finestre dell'organo (chi ne gestisce il calendario): sono una serie.
func (s *Service) PublishSlots(ctx context.Context, tx pgx.Tx, actor engine.Actor, bodyID string, in SlotsInput) (*SlotsResult, error) {
	b, err := s.publishableBody(ctx, tx, actor, bodyID)
	if err != nil {
		return nil, err
	}
	from, clock, err := checkSlotsInput(&in)
	if err != nil {
		return nil, err
	}
	// Il primo giorno, da `from` in poi, che cade nel giorno della settimana scelto.
	first := from
	for int(first.Weekday()+6)%7+1 != in.Weekday {
		first = first.AddDate(0, 0, 1)
	}
	hhmm := clock.Format("15:04")
	res := &SlotsResult{Created: []Slot{}, Holidays: []Holiday{}}
	ids, err := s.publishWeeks(ctx, tx, actor, b, in, first, hhmm, res)
	if err != nil {
		return nil, err
	}
	if in.Preview {
		return res, nil
	}
	if len(ids) > 0 {
		list, err := slotsByIds(ctx, tx, ids)
		if err != nil {
			return nil, err
		}
		res.Created = list
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.slot.publish", EntityType: "governance_body", EntityID: b.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		publishAudit{Created: len(ids), Existing: res.Existing, Weekday: in.Weekday, Capacity: in.Capacity, Meetings: ids, SkippedHolidays: res.Skipped}); err != nil {
		return nil, err
	}
	return res, nil
}

// publishableBody carica l'organo e verifica che l'attore lo gestisca e che sia prenotabile e non archiviato.
func (s *Service) publishableBody(ctx context.Context, tx pgx.Tx, actor engine.Actor, bodyID string) (*Body, error) {
	b, err := s.body(ctx, tx, actor, bodyID)
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("body_id", "body", "organo inesistente")
		}
		return nil, err
	}
	if !b.CanSchedule {
		return nil, engine.ErrForbidden
	}
	if b.Archived {
		return nil, engine.InvalidCode("validation.governance.body_archived", "body_id", "l'organo è archiviato")
	}
	if !b.Bookable {
		return nil, engine.InvalidCode("validation.agenda.not_bookable", "body_id", "l'organo non è prenotabile: attiva «Prenotabile» nelle sue impostazioni")
	}
	return b, nil
}

// checkSlotsInput valida i parametri di pubblicazione (normalizzando luogo e collegamento) e restituisce data iniziale e ora.
func checkSlotsInput(in *SlotsInput) (time.Time, time.Time, error) {
	from, err := time.Parse(time.DateOnly, strings.TrimSpace(in.From))
	if err != nil {
		return time.Time{}, time.Time{}, engine.DateInvalid("from", "data non valida, formato AAAA-MM-GG")
	}
	if in.Weeks < 1 || in.Weeks > 52 {
		return time.Time{}, time.Time{}, engine.OutOfRange("weeks", 1, 52, "le settimane vanno da 1 a 52")
	}
	if in.Weekday < 1 || in.Weekday > 7 {
		return time.Time{}, time.Time{}, engine.OutOfRange("weekday", 1, 7, "il giorno va da 1 (lunedì) a 7 (domenica)")
	}
	if in.Duration < 5 || in.Duration > 720 {
		return time.Time{}, time.Time{}, engine.OutOfRange("duration", 5, 720, "la durata va da 5 a 720 minuti")
	}
	if in.Capacity < 1 || in.Capacity > 50 {
		return time.Time{}, time.Time{}, engine.OutOfRange("capacity", 1, 50, "i posti vanno da 1 a 50")
	}
	clock, err := time.Parse("15:04", strings.TrimSpace(in.Time))
	if err != nil {
		return time.Time{}, time.Time{}, engine.InvalidCode("validation.agenda.time_invalid", "time", "ora non valida, formato HH:MM")
	}
	in.Location, in.Link = strings.TrimSpace(in.Location), strings.TrimSpace(in.Link)
	if in.Link != "" && !strings.HasPrefix(in.Link, "https://") && !strings.HasPrefix(in.Link, "http://") {
		return time.Time{}, time.Time{}, engine.InvalidCode("validation.governance.link_https", "link", "il collegamento deve iniziare con https://")
	}
	if len(in.Location) > 200 || len(in.Link) > 500 {
		return time.Time{}, time.Time{}, engine.InvalidCode("validation.governance.text_too_long", "location", "testo troppo lungo")
	}
	return from, clock, nil
}

// publishWeeks crea una finestra per settimana, saltando feste, doppioni e (in anteprima) le scritture; restituisce gli id creati.
func (s *Service) publishWeeks(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *Body, in SlotsInput, first time.Time, hhmm string, res *SlotsResult) ([]string, error) {
	var cal *calendar.Calendar
	if set, err := calendar.Load(ctx, tx); err == nil {
		cal = set.Default()
	}
	q := govsql.New(tx)
	var ids []string
	series := db.NewID()
	for w := 0; w < in.Weeks; w++ {
		id, err := s.publishWeek(ctx, q, actor, b, in, series, cal, first.AddDate(0, 0, 7*w), hhmm, res)
		if err != nil {
			return nil, err
		}
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// publishWeek tratta un giorno: restituisce l'id della finestra creata, vuoto se è saltato, già presente o solo in anteprima.
func (s *Service) publishWeek(ctx context.Context, q *govsql.Queries, actor engine.Actor, b *Body, in SlotsInput, series string, cal *calendar.Calendar, dayT time.Time, hhmm string, res *SlotsResult) (string, error) {
	day := dayT.Format(time.DateOnly)
	at, err := q.WindowAt(ctx, govsql.WindowAtParams{Day: day, Hhmm: hhmm})
	if err != nil {
		return "", err
	}
	if at.Before(time.Now()) {
		return "", engine.InvalidCode("validation.agenda.window_past", "from", "una finestra non può stare nel passato: scegli una data futura")
	}
	if cal != nil && cal.Holiday(dayT) {
		_, name := cal.Why(dayT)
		res.Holidays = append(res.Holidays, Holiday{Date: day, Name: name})
		if in.SkipHolidays {
			res.Skipped++
			return "", nil
		}
	}
	if in.Preview {
		res.Dates = append(res.Dates, day)
		return "", nil
	}
	dup, err := q.WindowExists(ctx, govsql.WindowExistsParams{BodyID: b.ID, At: at})
	if err != nil {
		return "", err
	}
	if dup {
		res.Existing++
		return "", nil
	}
	capacity, duration := int32(in.Capacity), int32(in.Duration)
	id, err := q.CreateWindow(ctx, govsql.CreateWindowParams{BodyID: b.ID, At: at, Title: "Finestra di " + b.Name, Location: in.Location,
		Link: in.Link, CreatedBy: sqlval.OptionalString(actor.MemberID), Capacity: &capacity, DurationMinutes: &duration, SeriesID: &series})
	if err != nil {
		return "", err
	}
	if err := q.SeedAttendance(ctx, govsql.SeedAttendanceParams{MeetingID: id, BodyID: b.ID}); err != nil {
		return "", err
	}
	return id, nil
}

// publishAudit è ciò che il registro conserva della pubblicazione di finestre.
type publishAudit struct {
	Created         int      `json:"created"`
	Existing        int      `json:"existing"`
	Weekday         int      `json:"weekday"`
	Capacity        int      `json:"capacity"`
	Meetings        []string `json:"meetings"`
	SkippedHolidays int      `json:"skipped_holidays"`
}

// Slots elenca le finestre dalla data indicata (oggi, se manca) per un organo, o per tutti i prenotabili.
// Con onlyOpen solo quelle che si possono ancora prenotare.
func (s *Service) Slots(ctx context.Context, tx pgx.Tx, actor engine.Actor, bodyID string, from, to *time.Time, onlyOpen bool) (*SlotList, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	out := &SlotList{Items: []Slot{}, Bodies: []SlotsBody{}}
	bodies, err := s.Bodies(ctx, tx, actor, false)
	if err != nil {
		return nil, err
	}
	for _, b := range bodies {
		if b.Bookable && (bodyID == "" || b.ID == bodyID) {
			out.Bodies = append(out.Bodies, SlotsBody{ID: b.ID, Name: b.Name, SlotMinutes: b.SlotMinutes, OutcomeDays: b.OutcomeDays, CanManage: b.CanSchedule})
		}
	}
	if bodyID != "" && len(out.Bodies) == 0 {
		// L'organo non c'è o non è prenotabile: nessuna finestra.
		return out, nil
	}
	rows, err := govsql.New(tx).SlotsInRange(ctx, govsql.SlotsInRangeParams{FromAt: from, ToAt: to, BodyID: bodyID, OnlyOpen: onlyOpen})
	if err != nil {
		return nil, err
	}
	list := make([]Slot, len(rows))
	for i, r := range rows {
		list[i] = newSlot(r.ID, r.BodyID, r.Name, r.ScheduledAt, r.DurationMinutes, r.Capacity, r.Booked, r.SlotMinutes, r.Location, r.Link, r.Status)
	}
	for _, sl := range list {
		if onlyOpen && !sl.Open {
			continue
		}
		out.Items = append(out.Items, sl)
	}
	if err := attachBookers(ctx, tx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// attachBookers aggiunge a ogni finestra chi ha prenotato, ma solo per gli organi che l'attore gestisce.
func attachBookers(ctx context.Context, tx pgx.Tx, out *SlotList) error {
	manage := map[string]bool{}
	for _, bd := range out.Bodies {
		manage[bd.ID] = bd.CanManage
	}
	// Chi gestisce l'organo vede anche chi ha prenotato: sa chi tocca un annullamento o uno spostamento.
	var ids []string
	for _, sl := range out.Items {
		if manage[sl.BodyID] && sl.Booked > 0 {
			ids = append(ids, sl.MeetingID)
		}
	}
	if len(ids) > 0 {
		bookers, err := govsql.New(tx).SlotBookers(ctx, ids)
		if err != nil {
			return err
		}
		by := map[string][]SlotBooker{}
		for _, r := range bookers {
			by[r.MeetingID] = append(by[r.MeetingID], SlotBooker{Key: r.Ref, Title: r.Title, By: r.BookedBy})
		}
		for i := range out.Items {
			out.Items[i].Bookers = by[out.Items[i].MeetingID]
		}
	}
	return nil
}

// newSlot compone la finestra dalle colonne della query e dice se è ancora prenotabile.
func newSlot(id, bodyID, body string, at time.Time, duration *int32, capacity, booked, slotMinutes int32, location, link, status string) Slot {
	sl := Slot{MeetingID: id, BodyID: bodyID, Body: body, ScheduledAt: at, Capacity: int(capacity), Booked: int(booked),
		SlotMinutes: int(slotMinutes), Location: location, Link: link, Status: status}
	if duration != nil {
		d := int(*duration)
		sl.DurationMinutes = &d
	}
	sl.Free = max(sl.Capacity-sl.Booked, 0)
	sl.Open = (sl.Status == Planned || sl.Status == Convened) && sl.ScheduledAt.After(time.Now()) && sl.Free > 0
	return sl
}

// slotsByIds legge le finestre indicate, in ordine di data.
func slotsByIds(ctx context.Context, tx pgx.Tx, ids []string) ([]Slot, error) {
	rows, err := govsql.New(tx).SlotsByIds(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Slot, len(rows))
	for i, r := range rows {
		out[i] = newSlot(r.ID, r.BodyID, r.Name, r.ScheduledAt, r.DurationMinutes, r.Capacity, r.Booked, r.SlotMinutes, r.Location, r.Link, r.Status)
	}
	return out, nil
}

// CancelSlot annulla una finestra, con la motivazione: le prenotazioni cadono e chi le aveva fatte lo sa.
func (s *Service) CancelSlot(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, reason string) (*Slot, error) {
	if !uuidRe.MatchString(meetingID) {
		return nil, engine.ErrNotFound
	}
	capacity, err := govsql.New(tx).MeetingCapacity(ctx, meetingID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if capacity == nil {
		return nil, engine.InvalidCode("validation.agenda.not_a_window", "meeting", "questa seduta non è una finestra prenotabile")
	}
	if _, err := s.SetStatus(ctx, tx, actor, meetingID, Cancelled, reason); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.slot.cancel", EntityType: "meeting", EntityID: meetingID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	list, err := slotsByIds(ctx, tx, []string{meetingID})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// RunBookingReminders manda i solleciti degli esiti promessi: il giorno prima della data e il giorno dopo,
// a presidente e segretario, una volta sola ciascuno.
func (s *Service) RunBookingReminders(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "booking_reminders")
		n, err := s.CheckBookingReminders(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("solleciti degli esiti degli organi", "error", err)
		} else if n > 0 {
			log.Info("solleciti degli esiti degli organi", "reminders", n)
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

// CheckBookingReminders controlla tutte le organizzazioni (l'elenco passa dal ruolo di piattaforma, il resto
// gira sotto RLS) e restituisce quanti solleciti ha mandato.
func (s *Service) CheckBookingReminders(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := govsql.New(d.Owner).TenantsWithPromises(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.CheckBookingRemindersTenant(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckBookingRemindersTenant manda i solleciti di un'organizzazione. È idempotente: ogni sollecito parte una
// volta sola per data promessa (una data cambiata li riapre).
func (s *Service) CheckBookingRemindersTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	if off, err := modules.AllOff(ctx, tx, modules.Demand, modules.Projects, modules.Devsecops, modules.GRC); err != nil || off {
		return 0, err
	}
	q := govsql.New(tx)
	list, err := q.DueReminders(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, d := range list {
		officers, err := officerIDs(ctx, tx, d.BodyID)
		if err != nil {
			return n, err
		}
		event := "remind_before"
		mark := q.MarkRemindBefore
		if d.Overdue {
			event = "remind_after"
			// Scaduta: il sollecito del giorno prima non ha più senso, si chiude insieme a quello del giorno dopo.
			mark = q.MarkRemindAfter
		}
		if err := mark(ctx, d.ID); err != nil {
			return n, err
		}
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: d.ElementID, Members: officers},
			struct {
				Event     string `json:"event"`
				MeetingID string `json:"meeting_id"`
				Body      string `json:"body"`
				Date      string `json:"date"`
			}{event, d.MeetingID, d.BodyName, d.PromisedOn}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
