package governance

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/i18n"
)

// «Cambia giorno o ora» su una serie di finestre (verifica di usabilità, K20): chi voleva solo passare dal martedì al
// giovedì non deve pubblicare le nuove e annullare le vecchie una per una. Ogni finestra resta la stessa seduta, con le
// sue prenotazioni: cambia solo il quando. Chi gestisce l'organo vede prima cosa si sposta e chi viene avvisato;
// i partecipanti e chi ha prenotato ricevono l'avviso con la data di prima e quella nuova.

// SlotsMoveInput sposta le finestre indicate: Weekday (1 lunedì … 7 domenica; 0 = invariato) dentro la stessa
// settimana, Time (HH:MM; vuoto = invariata) nel fuso dell'organizzazione.
type SlotsMoveInput struct {
	Meetings []string `json:"meetings"`
	Weekday  int      `json:"weekday"`
	Time     string   `json:"time"`
	Note     string   `json:"note"`
	Preview  bool     `json:"preview"`
}

// SlotMove è una finestra spostata (o da spostare, in anteprima).
type SlotMove struct {
	MeetingID string    `json:"meeting_id"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	Bookings  int       `json:"bookings"`
	IsHoliday bool      `json:"is_holiday"` // la nuova data è un giorno di festa o di chiusura
	Holiday   string    `json:"holiday,omitempty"`
}

// SlotsMoveResult: le finestre spostate, le prenotazioni che le seguono e le persone avvisate (in anteprima, quelle che lo saranno).
type SlotsMoveResult struct {
	Moves    []SlotMove `json:"moves"`
	Bookings int        `json:"bookings"`
	Notified int        `json:"notified"`
}

type movePending struct {
	m  *Meeting
	at time.Time
}

type moveBooking struct {
	el string
	by *string
}

// MoveSlots sposta una serie di finestre; ogni finestra la può spostare chi gestisce il suo organo.
func (s *Service) MoveSlots(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SlotsMoveInput) (*SlotsMoveResult, error) {
	if len(in.Meetings) == 0 || len(in.Meetings) > 60 {
		return nil, engine.OutOfRange("meetings", 1, 60, "scegli da 1 a 60 finestre")
	}
	if in.Weekday < 0 || in.Weekday > 7 {
		return nil, engine.OutOfRange("weekday", 1, 7, "il giorno va da 1 (lunedì) a 7 (domenica)")
	}
	hhmm := strings.TrimSpace(in.Time)
	if hhmm != "" {
		if _, err := time.Parse("15:04", hhmm); err != nil {
			return nil, engine.InvalidCode("validation.agenda.time_invalid", "time", "ora non valida, formato HH:MM")
		}
	}
	if in.Weekday == 0 && hhmm == "" {
		return nil, engine.Required("weekday", "scegli il nuovo giorno o la nuova ora")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	var cal *calendar.Calendar
	if set, err := calendar.Load(ctx, tx); err == nil {
		cal = set.Default()
	}
	res := &SlotsMoveResult{Moves: []SlotMove{}}
	seen := map[string]bool{}
	var todo []movePending
	var ids []string
	for _, id := range in.Meetings {
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
		m, err := s.head(ctx, tx, actor, id, !in.Preview)
		if err != nil {
			return nil, err
		}
		if !m.CanManage {
			return nil, engine.ErrForbidden
		}
		var capacity *int
		if err := tx.QueryRow(ctx, `select capacity from meetings where id = $1`, id).Scan(&capacity); err != nil {
			return nil, err
		}
		if capacity == nil {
			return nil, engine.InvalidCode("validation.agenda.not_a_window", "meetings", "questa seduta non è una finestra prenotabile")
		}
		if m.Status != Planned && m.Status != Convened {
			return nil, engine.InvalidParams("validation.governance.meeting_status_locked", "meetings", map[string]any{"status": StatusNames[m.Status]},
				"la seduta è %s: data e ora non si cambiano più", StatusNames[m.Status])
		}
		oldDay, oldHour, err := localDay(ctx, tx, m.ScheduledAt)
		if err != nil {
			return nil, err
		}
		d, err := time.Parse(time.DateOnly, oldDay)
		if err != nil {
			return nil, err
		}
		if in.Weekday > 0 {
			cur := int(d.Weekday()+6)%7 + 1
			d = d.AddDate(0, 0, in.Weekday-cur)
		}
		hour := oldHour
		if hhmm != "" {
			hour = hhmm
		}
		var at time.Time
		if err := tx.QueryRow(ctx, `select (($1::date + $2::time) at time zone coalesce((select t.default_timezone from tenants t where t.id = app_tenant()), 'Europe/Rome'))`,
			d.Format(time.DateOnly), hour).Scan(&at); err != nil {
			return nil, err
		}
		if at.Before(time.Now()) {
			return nil, engine.InvalidCode("validation.agenda.window_past", "meetings", "la nuova data è già passata: scegli un giorno futuro")
		}
		if !at.Equal(m.ScheduledAt) {
			var dup bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from meetings where body_id = $1 and scheduled_at = $2 and capacity is not null and status <> 'cancelled' and id <> $3)`,
				m.BodyID, at, id).Scan(&dup); err != nil {
				return nil, err
			}
			if dup {
				return nil, engine.InvalidCode("validation.agenda.window_exists", "meetings", "c'è già una finestra a quella data e ora: scegli un altro giorno o un'altra ora")
			}
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*)::int from meeting_bookings where meeting_id = $1 and status = 'booked'`, id).Scan(&n); err != nil {
			return nil, err
		}
		mv := SlotMove{MeetingID: id, From: m.ScheduledAt, To: at, Bookings: n}
		if cal != nil && cal.Holiday(d) {
			mv.IsHoliday = true
			_, mv.Holiday = cal.Why(d)
		}
		res.Moves = append(res.Moves, mv)
		res.Bookings += n
		if !at.Equal(m.ScheduledAt) {
			todo = append(todo, movePending{m, at})
		}
	}
	// Persone da avvisare: chi ha prenotato e chi partecipa alle finestre, una volta sola, senza chi sposta.
	if err := tx.QueryRow(ctx, `select count(distinct x)::int from (
		select b.booked_by as x from meeting_bookings b where b.meeting_id = any($1::uuid[]) and b.status = 'booked'
		union select a.member_id from meeting_attendance a where a.meeting_id = any($1::uuid[])
		union select g.chair_id from meetings m join governance_bodies g on g.id = m.body_id where m.id = any($1::uuid[])
		union select g.secretary_id from meetings m join governance_bodies g on g.id = m.body_id where m.id = any($1::uuid[])) s
		where x is not null and x::text <> $2`, ids, actor.MemberID).Scan(&res.Notified); err != nil {
		return nil, err
	}
	if in.Preview {
		return res, nil
	}
	for _, p := range todo {
		if _, err := tx.Exec(ctx, `update meetings set scheduled_at = $2 where id = $1`, p.m.ID, p.at); err != nil {
			return nil, err
		}
		if err := s.agendaMoved(ctx, tx, actor, p.m, p.at); err != nil {
			return nil, err
		}
		if err := s.notifyParticipants(ctx, tx, actor, p.m, "moved", p.at, p.m.ScheduledAt, p.m.Title, p.m.Location, p.m.Link, ""); err != nil {
			return nil, err
		}
		// Chi ha prenotato: la prenotazione resta, cambia il quando.
		brs, err := tx.Query(ctx, `select element_id::text, booked_by::text from meeting_bookings where meeting_id = $1 and status = 'booked'`, p.m.ID)
		if err != nil {
			return nil, err
		}
		var list []moveBooking
		for brs.Next() {
			var b moveBooking
			if err := brs.Scan(&b.el, &b.by); err != nil {
				brs.Close()
				return nil, err
			}
			list = append(list, b)
		}
		brs.Close()
		day, hour, err := localDay(ctx, tx, p.at)
		if err != nil {
			return nil, err
		}
		before, _, err := localDay(ctx, tx, p.m.ScheduledAt)
		if err != nil {
			return nil, err
		}
		for _, b := range list {
			if err := engine.AddActivity(ctx, tx, b.el, actor.MemberID, "booking", "moved", map[string]any{"meeting_id": p.m.ID, "body": p.m.Body, "scheduled_at": p.at, "before": p.m.ScheduledAt}, nil); err != nil {
				return nil, err
			}
			if b.by != nil && *b.by != actor.MemberID {
				if err := notifyDate(ctx, tx, actor.MemberID, b.el, "window_moved", []string{*b.by}, p.m.ID, p.m.Body, day,
					map[string]any{"time": hour, "before": before}); err != nil {
					return nil, err
				}
			}
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "governance.slot.move", EntityType: "meeting", EntityID: p.m.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"from": p.m.ScheduledAt, "to": p.at, "bookings": len(list), "note": in.Note}}); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.meeting.window_moved": {It: "La finestra di {body} del {before} è passata al {date} alle {time}: la prenotazione di {key} resta valida",
			En: "The {body} slot on {before} moved to {date} at {time}: the booking of {key} still stands"},
	})
}
