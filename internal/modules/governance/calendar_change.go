package governance

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
)

// Cambiare o annullare dal calendario: una seduta sola oppure tutta la serie ancora da tenere. Si vede prima che cosa
// cambia e quante persone vengono avvisate; per una serie parte un avviso solo, non uno per seduta.

// Su che cosa agisce un cambiamento.
const (
	ScopeOne    = "one"
	ScopeSeries = "series"
)

// CalendarChange è un cambiamento: ciò che è assente resta com'è. Su una serie Start sposta tutte le sedute dello
// stesso numero di giorni e, se cambia l'ora, le porta tutte alla nuova ora.
type CalendarChange struct {
	Scope    string  `json:"scope"`
	Start    *string `json:"start"` // RFC 3339, la nuova data della seduta su cui si agisce
	Duration *int    `json:"duration"`
	Title    *string `json:"title"`
	Location *string `json:"location"`
	Link     *string `json:"link"`
	Capacity *int    `json:"capacity"` // 0 = non si prenota più
	Preview  bool    `json:"preview"`
}

// CalendarCancel annulla una seduta o la serie.
type CalendarCancel struct {
	Scope   string `json:"scope"`
	Reason  string `json:"reason"`
	Preview bool   `json:"preview"`
}

// CalendarCancelled dice quante sedute e prenotazioni cadono e quante persone lo sanno.
type CalendarCancelled struct {
	Meetings int `json:"meetings"`
	Bookings int `json:"bookings"`
	Notified int `json:"notified"`
}

// sessionChange è una seduta con i valori nuovi.
type sessionChange struct {
	m                     *Meeting
	at                    time.Time
	title, location, link string
	duration, capacity    *int
}

func (c sessionChange) moves() bool { return !c.at.Equal(c.m.ScheduledAt) }

// tellsPeople dice se il cambiamento riguarda chi partecipa: la data o il luogo.
func (c sessionChange) tellsPeople() bool {
	return c.moves() || c.location != c.m.Location || c.link != c.m.Link
}

// ChangeSessions sposta o modifica dal calendario una seduta o la sua serie.
func (s *Service) ChangeSessions(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CalendarChange) (*SlotsMoveResult, error) {
	list, err := s.scopeSessions(ctx, tx, actor, id, in.Scope, !in.Preview)
	if err != nil {
		return nil, err
	}
	shift, err := in.shift(ctx, tx, list, id)
	if err != nil {
		return nil, err
	}
	res := &SlotsMoveResult{Moves: []SlotMove{}}
	cal, ids := orgCalendar(ctx, tx), meetingIDs(list)
	todo := make([]sessionChange, 0, len(list))
	for _, m := range list {
		c, mv, err := s.planChange(ctx, tx, m, in, shift, ids, cal)
		if err != nil {
			return nil, err
		}
		todo = append(todo, c)
		res.Moves = append(res.Moves, mv)
		res.Bookings += mv.Bookings
	}
	// Titolo, durata e posti non avvisano nessuno: cambia il quando o il dove.
	if slices.ContainsFunc(todo, sessionChange.tellsPeople) {
		if res.Notified, err = slotPeople(ctx, tx, actor, ids); err != nil {
			return nil, err
		}
	}
	if in.Preview {
		return res, nil
	}
	for _, c := range todo {
		if err := s.applyChange(ctx, tx, actor, c, len(todo) > 1); err != nil {
			return nil, err
		}
	}
	if len(todo) > 1 {
		return res, s.notifySeriesChanged(ctx, tx, actor, todo)
	}
	return res, nil
}

// scopeSessions carica le sedute su cui si agisce, con il permesso e lo stato già controllati.
func (s *Service) scopeSessions(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, scope string, lock bool) ([]*Meeting, error) {
	if scope != ScopeOne && scope != ScopeSeries {
		return nil, engine.InvalidValue("scope", "scegli se cambiare solo questa seduta o tutta la serie")
	}
	m, err := s.head(ctx, tx, actor, id, lock)
	if err != nil {
		return nil, err
	}
	if !m.CanSchedule {
		return nil, engine.ErrForbidden
	}
	if err := m.stillOpen(); err != nil {
		return nil, err
	}
	if scope == ScopeOne || m.SeriesID == "" {
		return []*Meeting{m}, nil
	}
	ids, err := govsql.New(tx).SeriesMeetings(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]*Meeting, 0, len(ids))
	for _, sid := range ids {
		one := m
		if sid != id {
			if one, err = s.head(ctx, tx, actor, sid, lock); err != nil {
				return nil, err
			}
		}
		out = append(out, one)
	}
	return out, nil
}

func meetingIDs(list []*Meeting) []string {
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = m.ID
	}
	return out
}

// sessionShift è lo spostamento chiesto: di quanti giorni e a che ora (vuota = invariata).
type sessionShift struct {
	anchor string    // la seduta indicata
	at     time.Time // il suo nuovo istante, zero se non si sposta
	days   int
	hour   string
}

func (in *CalendarChange) shift(ctx context.Context, tx pgx.Tx, list []*Meeting, id string) (sessionShift, error) {
	sh := sessionShift{anchor: id}
	if in.Start == nil {
		return sh, nil
	}
	at, err := time.Parse(time.RFC3339, *in.Start)
	if err != nil {
		return sh, engine.InvalidCode("validation.governance.datetime_invalid", "start", "data e ora non valide (RFC 3339, es. 2027-01-12T15:00:00+01:00)")
	}
	i := slices.IndexFunc(list, func(m *Meeting) bool { return m.ID == id })
	oldDay, oldHour, err := localDay(ctx, tx, list[i].ScheduledAt)
	if err != nil {
		return sh, err
	}
	newDay, newHour, err := localDay(ctx, tx, at)
	if err != nil {
		return sh, err
	}
	from, err := time.Parse(time.DateOnly, oldDay)
	if err != nil {
		return sh, err
	}
	to, err := time.Parse(time.DateOnly, newDay)
	if err != nil {
		return sh, err
	}
	sh.at, sh.days = at, int(to.Sub(from).Hours()/24)
	if newHour != oldHour {
		sh.hour = newHour
	}
	return sh, nil
}

// planChange calcola i valori nuovi di una seduta e controlla che si possano scrivere. moving sono le sedute che si
// spostano insieme: quella accanto libera il suo posto e non conta come occupata.
func (s *Service) planChange(ctx context.Context, tx pgx.Tx, m *Meeting, in CalendarChange, sh sessionShift, moving []string, cal *calendar.Calendar) (sessionChange, SlotMove, error) {
	c := sessionChange{m: m, at: m.ScheduledAt, title: m.Title, location: m.Location, link: m.Link, duration: in.Duration, capacity: in.Capacity}
	mv := SlotMove{MeetingID: m.ID, From: m.ScheduledAt}
	q := govsql.New(tx)
	day, err := s.movedTo(ctx, tx, &c, sh)
	if err != nil {
		return c, mv, err
	}
	if !c.at.Equal(m.ScheduledAt) {
		if c.at.Before(time.Now()) {
			return c, mv, errPast("start")
		}
		taken, err := q.SessionClash(ctx, govsql.SessionClashParams{BodyID: m.BodyID, At: c.at, ExceptIds: moving})
		if err != nil {
			return c, mv, err
		}
		if taken {
			return c, mv, engine.InvalidCode("validation.calendar.taken", "start", "l'organo ha già una seduta in quel momento: scegli un altro giorno o un'altra ora")
		}
		mv.IsHoliday, mv.Holiday = holidayOn(cal, day)
	}
	if err := c.texts(in); err != nil {
		return c, mv, err
	}
	booked, err := q.CountBookedSlots(ctx, m.ID)
	if err != nil {
		return c, mv, err
	}
	mv.To, mv.Bookings = c.at, int(booked)
	return c, mv, s.checkSeats(ctx, tx, m, in, int(booked))
}

// movedTo scrive il nuovo istante della seduta e ne restituisce il giorno nel fuso dell'organizzazione.
func (s *Service) movedTo(ctx context.Context, tx pgx.Tx, c *sessionChange, sh sessionShift) (time.Time, error) {
	if sh.at.IsZero() {
		return time.Time{}, nil
	}
	day, hour, err := localDay(ctx, tx, c.m.ScheduledAt)
	if err != nil {
		return time.Time{}, err
	}
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return time.Time{}, err
	}
	d = d.AddDate(0, 0, sh.days)
	if c.m.ID == sh.anchor {
		c.at = sh.at
		return d, nil
	}
	if sh.hour != "" {
		hour = sh.hour
	}
	c.at, err = govsql.New(tx).WindowAt(ctx, govsql.WindowAtParams{Day: d.Format(time.DateOnly), Hhmm: hour})
	return d, err
}

// texts applica titolo, luogo e collegamento nuovi, con gli stessi limiti di una seduta che nasce.
func (c *sessionChange) texts(in CalendarChange) error {
	mi := MeetingInput{Title: keep(in.Title, c.title), Location: keep(in.Location, c.location), Link: keep(in.Link, c.link),
		ScheduledAt: c.at.Format(time.RFC3339)}
	if _, err := mi.parse(); err != nil {
		return err
	}
	if mi.Title != "" {
		c.title = mi.Title
	}
	c.location, c.link = mi.Location, mi.Link
	return nil
}

// keep è il valore nuovo, oppure quello di prima se non è stato mandato.
func keep(v *string, old string) string {
	if v == nil {
		return old
	}
	return *v
}

// checkSeats controlla durata e posti: non si scende sotto le prenotazioni già fatte.
func (s *Service) checkSeats(ctx context.Context, tx pgx.Tx, m *Meeting, in CalendarChange, booked int) error {
	if in.Duration != nil {
		if err := checkDuration(*in.Duration); err != nil {
			return err
		}
	}
	if in.Capacity == nil {
		return nil
	}
	if *in.Capacity < booked {
		return engine.InvalidCode("validation.calendar.seats_booked", "capacity", "i posti non possono essere meno delle prenotazioni già fatte")
	}
	if *in.Capacity == 0 {
		return nil
	}
	b, err := s.body(ctx, tx, m.actor, m.BodyID)
	if err != nil {
		return err
	}
	return checkCapacity(b, *in.Capacity)
}

// applyChange scrive i valori nuovi e ne avvisa partecipanti, richieste all'ordine del giorno e chi ha prenotato.
// Con quiet i partecipanti li avvisa chi chiama, una volta per tutta la serie.
func (s *Service) applyChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, c sessionChange, quiet bool) error {
	q, m := govsql.New(tx), c.m
	if err := q.UpdateMeeting(ctx, govsql.UpdateMeetingParams{ID: m.ID, ScheduledAt: c.at, Title: c.title, Location: c.location, Link: c.link}); err != nil {
		return err
	}
	if c.duration != nil || c.capacity != nil {
		p := govsql.SetMeetingSlotParams{ID: m.ID, DurationMinutes: int32Of(c.duration), SetCapacity: c.capacity != nil}
		if c.capacity != nil && *c.capacity > 0 {
			p.Capacity = int32Of(c.capacity)
		}
		if err := q.SetMeetingSlot(ctx, p); err != nil {
			return err
		}
	}
	if err := s.refreshPlanned(ctx, tx, m); err != nil {
		return err
	}
	moved := c.moves()
	if moved {
		if err := s.agendaMoved(ctx, tx, actor, m, c.at); err != nil {
			return err
		}
		if err := s.bookersMoved(ctx, tx, actor, m, c.at); err != nil {
			return err
		}
	}
	if !quiet {
		if err := s.notifyChange(ctx, tx, actor, c, moved); err != nil {
			return err
		}
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.update", EntityType: "meeting", EntityID: m.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			ScheduledAt     time.Time `json:"scheduled_at"`
			ScheduledBefore time.Time `json:"scheduled_before"`
			Location        string    `json:"location"`
			LocationBefore  string    `json:"location_before"`
			Moved           bool      `json:"moved"`
			Duration        *int      `json:"duration,omitempty"`
		}{c.at, m.ScheduledAt, c.location, m.Location, moved, c.duration})
}

// notifyChange avvisa i partecipanti di una seduta spostata o, alla stessa data, con un altro luogo.
func (s *Service) notifyChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, c sessionChange, moved bool) error {
	switch {
	case moved:
		return s.notifyParticipants(ctx, tx, actor, c.m, "moved", c.at, c.m.ScheduledAt, c.title, c.location, c.link, "")
	case c.tellsPeople():
		return s.notifyParticipants(ctx, tx, actor, c.m, "relocated", c.at, c.at, c.title, c.location, c.link, "")
	}
	return nil
}

// refreshPlanned riallinea i partecipanti di una seduta non ancora convocata: l'avviso arriva a chi siede oggi
// nell'organo, non a chi ci sedeva quando la seduta è nata.
func (s *Service) refreshPlanned(ctx context.Context, tx pgx.Tx, m *Meeting) error {
	if m.Status != Planned {
		return nil
	}
	return refreshAttendance(ctx, tx, m.ID, m.BodyID)
}

func (s *Service) notifySeriesChanged(ctx context.Context, tx pgx.Tx, actor engine.Actor, list []sessionChange) error {
	if !slices.ContainsFunc(list, sessionChange.tellsPeople) {
		return nil
	}
	first := list[0]
	return s.notifySeries(ctx, tx, actor, first.m, "series_moved", len(list), first.at, first.location, first.link, "")
}

// notifySeries manda un avviso solo per tutta la serie: la prima data e quante sedute sono.
func (s *Service) notifySeries(ctx context.Context, tx pgx.Tx, actor engine.Actor, first *Meeting, event string, count int, at time.Time, location, link, reason string) error {
	day, hour, err := localDay(ctx, tx, at)
	if err != nil {
		return err
	}
	_, err = notify.MeetingChanged(ctx, tx, notify.MeetingNotice{Event: event, MeetingID: first.ID, ActorID: actor.MemberID, Body: first.Body,
		Title: first.Title, Date: day, Time: hour, Location: location, Link: link, Reason: reason, Count: count})
	return err
}

// CancelSessions annulla dal calendario una seduta o la sua serie, con la motivazione.
func (s *Service) CancelSessions(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CalendarCancel) (*CalendarCancelled, error) {
	list, err := s.scopeSessions(ctx, tx, actor, id, in.Scope, !in.Preview)
	if err != nil {
		return nil, err
	}
	res, q := &CalendarCancelled{Meetings: len(list)}, govsql.New(tx)
	for _, m := range list {
		n, err := q.CountBookedSlots(ctx, m.ID)
		if err != nil {
			return nil, err
		}
		res.Bookings += int(n)
	}
	if res.Notified, err = slotPeople(ctx, tx, actor, meetingIDs(list)); err != nil || in.Preview {
		return res, err
	}
	for _, m := range list {
		if err := s.setStatus(ctx, tx, actor, m, Cancelled, in.Reason, len(list) > 1); err != nil {
			return nil, err
		}
	}
	if len(list) > 1 {
		first := list[0]
		return res, s.notifySeries(ctx, tx, actor, first, "series_cancelled", len(list), first.ScheduledAt, first.Location, first.Link, strings.TrimSpace(in.Reason))
	}
	return res, nil
}

// slotPeople conta chi viene avvisato: partecipanti, presidente, segretario e chi ha prenotato, senza chi agisce.
func slotPeople(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) (int, error) {
	n, err := govsql.New(tx).CountSlotPeople(ctx, govsql.CountSlotPeopleParams{Ids: ids, ActorID: actor.MemberID})
	return int(n), err
}
