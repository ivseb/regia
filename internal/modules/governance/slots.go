package governance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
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

// PublishSlots crea le finestre dell'organo (presidente, segretario o governo del portafoglio).
func (s *Service) PublishSlots(ctx context.Context, tx pgx.Tx, actor engine.Actor, bodyID string, in SlotsInput) (*SlotsResult, error) {
	b, err := s.body(ctx, tx, actor, bodyID)
	if err != nil {
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("body_id", "body", "organo inesistente")
		}
		return nil, err
	}
	if !b.CanManage {
		return nil, engine.ErrForbidden
	}
	if b.Archived {
		return nil, engine.InvalidCode("validation.governance.body_archived", "body_id", "l'organo è archiviato")
	}
	if !b.Bookable {
		return nil, engine.InvalidCode("validation.agenda.not_bookable", "body_id", "l'organo non è prenotabile: attiva «Prenotabile» nelle sue impostazioni")
	}
	from, err := time.Parse(time.DateOnly, strings.TrimSpace(in.From))
	if err != nil {
		return nil, engine.DateInvalid("from", "data non valida, formato AAAA-MM-GG")
	}
	if in.Weeks < 1 || in.Weeks > 52 {
		return nil, engine.OutOfRange("weeks", 1, 52, "le settimane vanno da 1 a 52")
	}
	if in.Weekday < 1 || in.Weekday > 7 {
		return nil, engine.OutOfRange("weekday", 1, 7, "il giorno va da 1 (lunedì) a 7 (domenica)")
	}
	if in.Duration < 5 || in.Duration > 720 {
		return nil, engine.OutOfRange("duration", 5, 720, "la durata va da 5 a 720 minuti")
	}
	if in.Capacity < 1 || in.Capacity > 50 {
		return nil, engine.OutOfRange("capacity", 1, 50, "i posti vanno da 1 a 50")
	}
	clock, err := time.Parse("15:04", strings.TrimSpace(in.Time))
	if err != nil {
		return nil, engine.InvalidCode("validation.agenda.time_invalid", "time", "ora non valida, formato HH:MM")
	}
	in.Location, in.Link = strings.TrimSpace(in.Location), strings.TrimSpace(in.Link)
	if in.Link != "" && !strings.HasPrefix(in.Link, "https://") && !strings.HasPrefix(in.Link, "http://") {
		return nil, engine.InvalidCode("validation.governance.link_https", "link", "il collegamento deve iniziare con https://")
	}
	if len(in.Location) > 200 || len(in.Link) > 500 {
		return nil, engine.InvalidCode("validation.governance.text_too_long", "location", "testo troppo lungo")
	}
	// Il primo giorno, da `from` in poi, che cade nel giorno della settimana scelto.
	first := from
	for int(first.Weekday()+6)%7+1 != in.Weekday {
		first = first.AddDate(0, 0, 1)
	}
	hhmm := clock.Format("15:04")
	res := &SlotsResult{Created: []Slot{}, Holidays: []Holiday{}}
	var cal *calendar.Calendar
	if set, err := calendar.Load(ctx, tx); err == nil {
		cal = set.Default()
	}
	var ids []string
	for w := 0; w < in.Weeks; w++ {
		dayT := first.AddDate(0, 0, 7*w)
		day := dayT.Format(time.DateOnly)
		var at time.Time
		if err := tx.QueryRow(ctx, `select (($1::date + $2::time) at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))`,
			day, hhmm).Scan(&at); err != nil {
			return nil, err
		}
		if at.Before(time.Now()) {
			return nil, engine.InvalidCode("validation.agenda.window_past", "from", "una finestra non può stare nel passato: scegli una data futura")
		}
		if cal != nil && cal.Holiday(dayT) {
			_, name := cal.Why(dayT)
			res.Holidays = append(res.Holidays, Holiday{Date: day, Name: name})
			if in.SkipHolidays {
				res.Skipped++
				continue
			}
		}
		if in.Preview {
			res.Dates = append(res.Dates, day)
			continue
		}
		var dup bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from meetings where body_id = $1 and scheduled_at = $2 and capacity is not null and status <> 'cancelled')`,
			b.ID, at).Scan(&dup); err != nil {
			return nil, err
		}
		if dup {
			res.Existing++
			continue
		}
		var id string
		if err := tx.QueryRow(ctx, `insert into meetings (tenant_id, body_id, scheduled_at, status, title, location, link, created_by, capacity, duration_minutes)
			values (app_tenant(), $1, $2, 'planned', $3, $4, $5, $6, $7, $8) returning id::text`,
			b.ID, at, "Finestra di "+b.Name, in.Location, in.Link, sqlval.Nullable(actor.MemberID), in.Capacity, in.Duration).Scan(&id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `insert into meeting_attendance (tenant_id, meeting_id, member_id, voting, present)
			select app_tenant(), $1, e.member_id, e.voting, false from body_effective_members($2) e
			join members m on m.id = e.member_id and m.status = 'active'`, id, b.ID); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if in.Preview {
		return res, nil
	}
	if len(ids) > 0 {
		list, err := s.slots(ctx, tx, `m.id::text = any($1)`, ids)
		if err != nil {
			return nil, err
		}
		res.Created = list
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.slot.publish", EntityType: "governance_body", EntityID: b.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"created": len(ids), "existing": res.Existing, "weekday": in.Weekday, "capacity": in.Capacity, "meetings": ids, "skipped_holidays": res.Skipped}}); err != nil {
		return nil, err
	}
	return res, nil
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
			out.Bodies = append(out.Bodies, SlotsBody{ID: b.ID, Name: b.Name, SlotMinutes: b.SlotMinutes, OutcomeDays: b.OutcomeDays, CanManage: b.CanManage})
		}
	}
	if bodyID != "" && len(out.Bodies) == 0 {
		// L'organo non c'è o non è prenotabile: nessuna finestra.
		return out, nil
	}
	where := `m.scheduled_at >= coalesce($1::timestamptz, now() - interval '12 hours') and ($2::timestamptz is null or m.scheduled_at < $2)`
	args := []any{from, to}
	if bodyID != "" {
		where += ` and m.body_id::text = $3`
		args = append(args, bodyID)
	}
	if onlyOpen {
		where += ` and m.status in ('planned', 'convened') and m.scheduled_at > now()`
	}
	list, err := s.slots(ctx, tx, where+` and m.status <> 'cancelled' and bd.bookable and not bd.archived`, args...)
	if err != nil {
		return nil, err
	}
	manage := map[string]bool{}
	for _, bd := range out.Bodies {
		manage[bd.ID] = bd.CanManage
	}
	for _, sl := range list {
		if onlyOpen && !sl.Open {
			continue
		}
		out.Items = append(out.Items, sl)
	}
	// Chi gestisce l'organo vede anche chi ha prenotato: sa chi tocca un annullamento o uno spostamento.
	var ids []string
	for _, sl := range out.Items {
		if manage[sl.BodyID] && sl.Booked > 0 {
			ids = append(ids, sl.MeetingID)
		}
	}
	if len(ids) > 0 {
		rows, err := tx.Query(ctx, `select b.meeting_id::text, e.ref, e.title, coalesce(m.display_name, '')
			from meeting_bookings b join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
			left join members m on m.tenant_id = b.tenant_id and m.id = b.booked_by
			where b.meeting_id::text = any($1) and b.status <> 'cancelled' order by b.booked_at`, ids)
		if err != nil {
			return nil, err
		}
		by := map[string][]SlotBooker{}
		for rows.Next() {
			var id string
			var k SlotBooker
			if err := rows.Scan(&id, &k.Key, &k.Title, &k.By); err != nil {
				rows.Close()
				return nil, err
			}
			by[id] = append(by[id], k)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for i := range out.Items {
			out.Items[i].Bookers = by[out.Items[i].MeetingID]
		}
	}
	return out, nil
}

func (s *Service) slots(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]Slot, error) {
	rows, err := tx.Query(ctx, `select m.id, bd.id, bd.name, m.scheduled_at, m.duration_minutes, m.capacity,
			(select count(*) from meeting_bookings b where b.tenant_id = m.tenant_id and b.meeting_id = m.id and b.status <> 'cancelled')::int,
			bd.slot_minutes, m.location, m.link, m.status
		from meetings m join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
		where m.capacity is not null and `+where+` order by m.scheduled_at, m.id limit 300`, args...)
	if err != nil {
		return nil, err
	}
	var out []Slot
	for rows.Next() {
		var sl Slot
		if err := rows.Scan(&sl.MeetingID, &sl.BodyID, &sl.Body, &sl.ScheduledAt, &sl.DurationMinutes, &sl.Capacity, &sl.Booked, &sl.SlotMinutes, &sl.Location, &sl.Link, &sl.Status); err != nil {
			rows.Close()
			return nil, err
		}
		sl.Free = max(sl.Capacity-sl.Booked, 0)
		sl.Open = (sl.Status == Planned || sl.Status == Convened) && sl.ScheduledAt.After(time.Now()) && sl.Free > 0
		out = append(out, sl)
	}
	rows.Close()
	if out == nil {
		out = []Slot{}
	}
	return out, rows.Err()
}

// CancelSlot annulla una finestra, con la motivazione: le prenotazioni cadono e chi le aveva fatte lo sa.
func (s *Service) CancelSlot(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, reason string) (*Slot, error) {
	if !uuidRe.MatchString(meetingID) {
		return nil, engine.ErrNotFound
	}
	var capacity *int
	if err := tx.QueryRow(ctx, `select capacity from meetings where id = $1`, meetingID).Scan(&capacity); errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	} else if err != nil {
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
	list, err := s.slots(ctx, tx, `m.id = $1`, meetingID)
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
	rows, err := d.Owner.Query(ctx, `select distinct tenant_id::text from meeting_bookings where status = 'held' and promised_at is not null and delivered_at is null`)
	if err != nil {
		return 0, err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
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
	rows, err := tx.Query(ctx, `select b.id::text, b.element_id::text, b.meeting_id::text, to_char(b.promised_at, 'YYYY-MM-DD'), bd.id::text, bd.name,
			b.promised_at < `+tenantToday+`
		from meeting_bookings b join meetings m on m.tenant_id = b.tenant_id and m.id = b.meeting_id
		join governance_bodies bd on bd.tenant_id = m.tenant_id and bd.id = m.body_id
		where b.status = 'held' and b.promised_at is not null and b.delivered_at is null
		  and ((b.remind_before_at is null and b.promised_at - 1 <= `+tenantToday+`) or (b.remind_after_at is null and b.promised_at < `+tenantToday+`))
		order by b.promised_at, b.id for update of b`)
	if err != nil {
		return 0, err
	}
	type due struct {
		id, el, meeting, date, body, bodyName string
		overdue                               bool
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.el, &d.meeting, &d.date, &d.body, &d.bodyName, &d.overdue); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, d := range list {
		officers, err := officerIDs(ctx, tx, d.body)
		if err != nil {
			return n, err
		}
		event := "remind_before"
		col := `remind_before_at = now()`
		if d.overdue {
			event = "remind_after"
			// Scaduta: il sollecito del giorno prima non ha più senso, si chiude insieme a quello del giorno dopo.
			col = `remind_after_at = now(), remind_before_at = coalesce(remind_before_at, now())`
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf(`update meeting_bookings set %s where id = $1`, col), d.id); err != nil {
			return n, err
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: d.el, Members: officers,
			Payload: map[string]any{"event": event, "meeting_id": d.meeting, "body": d.bodyName, "date": d.date}}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
