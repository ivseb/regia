package governance

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/i18n"
)

// «Cambia giorno o ora» su una serie di finestre: chi voleva solo passare dal martedì al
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

// MoveSlots sposta una serie di finestre; ogni finestra la può spostare chi gestisce il suo organo.
func (s *Service) MoveSlots(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SlotsMoveInput) (*SlotsMoveResult, error) {
	hhmm, err := in.check()
	if err != nil {
		return nil, err
	}
	var cal *calendar.Calendar
	if set, err := calendar.Load(ctx, tx); err == nil {
		cal = set.Default()
	}
	q := govsql.New(tx)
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
		mv, err := s.planMove(ctx, tx, m, in.Weekday, hhmm, cal)
		if err != nil {
			return nil, err
		}
		res.Moves = append(res.Moves, mv)
		res.Bookings += mv.Bookings
		if !mv.To.Equal(m.ScheduledAt) {
			todo = append(todo, movePending{m, mv.To})
		}
	}
	// Persone da avvisare: chi ha prenotato e chi partecipa alle finestre, una volta sola, senza chi sposta.
	people, err := q.CountSlotPeople(ctx, govsql.CountSlotPeopleParams{Ids: ids, ActorID: actor.MemberID})
	if err != nil {
		return nil, err
	}
	res.Notified = int(people)
	if in.Preview {
		return res, nil
	}
	for _, p := range todo {
		if err := s.applyMove(ctx, tx, actor, p, in.Note); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// check valida la richiesta e restituisce l'ora scelta (vuota se invariata).
func (in *SlotsMoveInput) check() (string, error) {
	if len(in.Meetings) == 0 || len(in.Meetings) > 60 {
		return "", engine.OutOfRange("meetings", 1, 60, "scegli da 1 a 60 finestre")
	}
	if in.Weekday < 0 || in.Weekday > 7 {
		return "", engine.OutOfRange("weekday", 1, 7, "il giorno va da 1 (lunedì) a 7 (domenica)")
	}
	hhmm := strings.TrimSpace(in.Time)
	if hhmm != "" {
		if _, err := time.Parse("15:04", hhmm); err != nil {
			return "", engine.InvalidCode("validation.agenda.time_invalid", "time", "ora non valida, formato HH:MM")
		}
	}
	if in.Weekday == 0 && hhmm == "" {
		return "", engine.Required("weekday", "scegli il nuovo giorno o la nuova ora")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > 2000 {
		return "", engine.TooLong("note", 2000, "nota troppo lunga")
	}
	return hhmm, nil
}

// planMove controlla che la finestra si possa spostare e calcola il nuovo istante.
func (s *Service) planMove(ctx context.Context, tx pgx.Tx, m *Meeting, weekday int, hhmm string, cal *calendar.Calendar) (SlotMove, error) {
	q := govsql.New(tx)
	if !m.CanSchedule {
		return SlotMove{}, engine.ErrForbidden
	}
	capacity, err := q.MeetingCapacity(ctx, m.ID)
	if err != nil {
		return SlotMove{}, err
	}
	if capacity == nil {
		return SlotMove{}, engine.InvalidCode("validation.agenda.not_a_window", "meetings", "questa seduta non è una finestra prenotabile")
	}
	if m.Status != Planned && m.Status != Convened {
		return SlotMove{}, engine.InvalidParams("validation.governance.meeting_status_locked", "meetings", map[string]any{"status": StatusNames[m.Status]},
			"la seduta è %s: data e ora non si cambiano più", StatusNames[m.Status])
	}
	oldDay, oldHour, err := localDay(ctx, tx, m.ScheduledAt)
	if err != nil {
		return SlotMove{}, err
	}
	d, err := time.Parse(time.DateOnly, oldDay)
	if err != nil {
		return SlotMove{}, err
	}
	if weekday > 0 {
		cur := int(d.Weekday()+6)%7 + 1
		d = d.AddDate(0, 0, weekday-cur)
	}
	hour := oldHour
	if hhmm != "" {
		hour = hhmm
	}
	at, err := q.WindowAt(ctx, govsql.WindowAtParams{Day: d.Format(time.DateOnly), Hhmm: hour})
	if err != nil {
		return SlotMove{}, err
	}
	if at.Before(time.Now()) {
		return SlotMove{}, engine.InvalidCode("validation.agenda.window_past", "meetings", "la nuova data è già passata: scegli un giorno futuro")
	}
	if !at.Equal(m.ScheduledAt) {
		dup, err := q.WindowExistsOther(ctx, govsql.WindowExistsOtherParams{BodyID: m.BodyID, At: at, MeetingID: m.ID})
		if err != nil {
			return SlotMove{}, err
		}
		if dup {
			return SlotMove{}, engine.InvalidCode("validation.agenda.window_exists", "meetings", "c'è già una finestra a quella data e ora: scegli un altro giorno o un'altra ora")
		}
	}
	n, err := q.CountBookedSlots(ctx, m.ID)
	if err != nil {
		return SlotMove{}, err
	}
	mv := SlotMove{MeetingID: m.ID, From: m.ScheduledAt, To: at, Bookings: int(n)}
	if cal != nil && cal.Holiday(d) {
		mv.IsHoliday = true
		_, mv.Holiday = cal.Why(d)
	}
	return mv, nil
}

// applyMove sposta la finestra e ne avvisa partecipanti e chi aveva prenotato.
func (s *Service) applyMove(ctx context.Context, tx pgx.Tx, actor engine.Actor, p movePending, note string) error {
	q := govsql.New(tx)
	if err := q.RescheduleMeeting(ctx, govsql.RescheduleMeetingParams{ID: p.m.ID, At: p.at}); err != nil {
		return err
	}
	if err := s.refreshPlanned(ctx, tx, p.m); err != nil {
		return err
	}
	if err := s.agendaMoved(ctx, tx, actor, p.m, p.at); err != nil {
		return err
	}
	if err := s.notifyParticipants(ctx, tx, actor, p.m, "moved", p.at, p.m.ScheduledAt, p.m.Title, p.m.Location, p.m.Link, ""); err != nil {
		return err
	}
	booked, err := q.CountBookedSlots(ctx, p.m.ID)
	if err != nil {
		return err
	}
	if err := s.bookersMoved(ctx, tx, actor, p.m, p.at); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.slot.move", EntityType: "meeting", EntityID: p.m.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			From     time.Time `json:"from"`
			To       time.Time `json:"to"`
			Bookings int       `json:"bookings"`
			Note     string    `json:"note"`
		}{p.m.ScheduledAt, p.at, int(booked), note})
}

// bookersMoved avvisa chi aveva prenotato una seduta spostata: la prenotazione resta, cambia il quando.
func (s *Service) bookersMoved(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, at time.Time) error {
	list, err := govsql.New(tx).SlotBookings(ctx, m.ID)
	if err != nil || len(list) == 0 {
		return err
	}
	day, hour, err := localDay(ctx, tx, at)
	if err != nil {
		return err
	}
	before, _, err := localDay(ctx, tx, m.ScheduledAt)
	if err != nil {
		return err
	}
	for _, b := range list {
		if err := engine.AddActivity(ctx, tx, b.ElementID, actor.MemberID, "booking", "moved",
			meetingMoved{MeetingID: m.ID, Body: m.Body, ScheduledAt: at, Before: m.ScheduledAt}, nil); err != nil {
			return err
		}
		if b.BookedBy != nil && *b.BookedBy != actor.MemberID {
			if err := notifyDate(ctx, tx, actor.MemberID, b.ElementID, "window_moved", []string{*b.BookedBy}, m.ID, m.Body, day, &hour, &before); err != nil {
				return err
			}
		}
	}
	return nil
}

func init() {
	i18n.Register(map[string]i18n.Msg{
		"notify.meeting.window_moved": {It: "La finestra di {body} del {before} è passata al {date} alle {time}: la prenotazione di {key} resta valida",
			En: "The {body} slot on {before} moved to {date} at {time}: the booking of {key} still stands"},
	})
}
