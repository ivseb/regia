package governance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Il calendario dell'organo: chi ne fa parte crea le sedute, una sola o ripetute, direttamente dal calendario.
// Le sedute di una ripetizione condividono series_id e si cambiano poi una per volta o tutte (calendar_change.go).

// Chi gestisce il calendario di un organo (governance_bodies.calendar_by).
const (
	CalendarByMembers  = "members"  // tutti i membri, diretti o tramite un gruppo
	CalendarByOfficers = "officers" // solo presidente e segretario
)

// CalendarInput crea una seduta o, con Repeat, una serie.
type CalendarInput struct {
	BodyID   string `json:"body_id"`
	Title    string `json:"title"`
	Start    string `json:"start"`    // RFC 3339
	Duration int    `json:"duration"` // minuti
	Location string `json:"location"`
	Link     string `json:"link"`
	// Capacity: quante iniziative si possono prenotare, se l'organo è prenotabile; assente = la seduta non si prenota.
	Capacity *int            `json:"capacity"`
	Repeat   *CalendarRepeat `json:"repeat"`
	// SkipHolidays: salta le date che cadono in un giorno di festa o di chiusura.
	SkipHolidays bool `json:"skip_holidays"`
	// Preview: non scrive niente, dice solo quali date verrebbero.
	Preview bool `json:"preview"`
}

// CalendarDate è una data della serie, con la festa in cui cade o la seduta che c'è già.
type CalendarDate struct {
	At        time.Time `json:"at"`
	IsHoliday bool      `json:"is_holiday"`
	Holiday   string    `json:"holiday,omitempty"`
	// Taken: l'organo ha già una seduta in quel momento, quindi non se ne crea un'altra.
	Taken bool `json:"taken"`
}

// CalendarCreated è l'esito: le sedute nate e le date considerate (in anteprima solo le date).
type CalendarCreated struct {
	Meetings []string       `json:"meetings"`
	Dates    []CalendarDate `json:"dates"`
	Skipped  int            `json:"skipped"`
	Existing int            `json:"existing"`
	// Notified: quante persone dell'organo ricevono l'avviso, uno solo anche per una serie.
	Notified int `json:"notified"`
}

// memberSchedules dice se l'attore gestisce il calendario perché siede nell'organo e l'organo lo consente ai membri.
func memberSchedules(ctx context.Context, tx pgx.Tx, actor engine.Actor, bodyID string) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	return govsql.New(tx).MemberSchedules(ctx, govsql.MemberSchedulesParams{BodyID: bodyID, MemberID: actor.MemberID})
}

// ScheduleSessions crea dal calendario una seduta o una serie.
func (s *Service) ScheduleSessions(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CalendarInput) (*CalendarCreated, error) {
	b, err := s.schedulableBody(ctx, tx, actor, in.BodyID)
	if err != nil {
		return nil, err
	}
	at, err := in.check(b)
	if err != nil {
		return nil, err
	}
	res, err := s.calendarDates(ctx, tx, b, in, at)
	if err != nil {
		return nil, err
	}
	// Una seduta già tenuta che si registra adesso non ha nessuno da avvisare.
	future := at.After(time.Now())
	if future {
		people, err := govsql.New(tx).CountBodyPeople(ctx, govsql.CountBodyPeopleParams{BodyID: b.ID, ActorID: actor.MemberID})
		if err != nil {
			return nil, err
		}
		if people != nil {
			res.Notified = int(*people)
		}
	}
	if in.Preview {
		return res, nil
	}
	series := ""
	if in.Repeat != nil {
		series = db.NewID()
	}
	for _, d := range res.Dates {
		if d.Taken || (d.IsHoliday && in.SkipHolidays) {
			continue
		}
		// Le richieste in attesa vanno all'ordine del giorno della prima seduta, non di tutte.
		id, _, err := s.insertSession(ctx, tx, actor, b, newSession{at: d.At, title: in.Title, location: in.Location, link: in.Link,
			duration: &in.Duration, capacity: in.Capacity, series: series, propose: len(res.Meetings) == 0})
		if err != nil {
			return nil, err
		}
		res.Meetings = append(res.Meetings, id)
	}
	if len(res.Meetings) == 0 {
		return nil, engine.InvalidCode("validation.calendar.nothing_to_create", "repeat", "nessuna data da creare: cadono tutte in giorni di festa o c'è già una seduta")
	}
	if future {
		if err := s.notifyCreated(ctx, tx, actor, res.Meetings); err != nil {
			return nil, err
		}
	}
	if in.Repeat == nil {
		return res, s.auditCreated(ctx, tx, actor, b.ID, res.Meetings[0], res.Dates[0].At, 0)
	}
	return res, audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.calendar.series", EntityType: "governance_body", EntityID: b.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Meetings []string `json:"meetings"`
			Every    string   `json:"every"`
			Until    string   `json:"until"`
			Skipped  int      `json:"skipped"`
		}{res.Meetings, in.Repeat.Every, in.Repeat.Until, res.Skipped})
}

// notifyCreated avvisa l'organo delle sedute nuove, con un messaggio solo per tutta la serie.
func (s *Service) notifyCreated(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) error {
	m, err := s.head(ctx, tx, actor, ids[0], false)
	if err != nil {
		return err
	}
	event := "scheduled"
	if len(ids) > 1 {
		event = "series_scheduled"
	}
	return s.notifySeries(ctx, tx, actor, m, event, len(ids), m.ScheduledAt, m.Location, m.Link, "")
}

// schedulableBody carica l'organo e verifica che l'attore ne gestisca il calendario e che non sia archiviato.
func (s *Service) schedulableBody(ctx context.Context, tx pgx.Tx, actor engine.Actor, bodyID string) (*Body, error) {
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
	return b, nil
}

// check valida la richiesta, ne ripulisce i testi e restituisce l'istante della prima seduta.
func (in *CalendarInput) check(b *Body) (time.Time, error) {
	mi := MeetingInput{Title: in.Title, ScheduledAt: in.Start, Location: in.Location, Link: in.Link}
	at, err := mi.parse()
	if err != nil {
		return at, err
	}
	in.Title, in.Location, in.Link = mi.Title, mi.Location, mi.Link
	if err := checkDuration(in.Duration); err != nil {
		return at, err
	}
	if in.Capacity != nil {
		if err := checkCapacity(b, *in.Capacity); err != nil {
			return at, err
		}
	}
	if in.Repeat != nil {
		if err := in.Repeat.check(); err != nil {
			return at, err
		}
	}
	// Una seduta già tenuta si può registrare; una serie o una finestra da prenotare nel passato no.
	if (in.Repeat != nil || in.Capacity != nil) && at.Before(time.Now()) {
		return at, errPast("start")
	}
	return at, nil
}

func errPast(field string) error {
	return engine.InvalidCode("validation.calendar.past", field, "la data è già passata: scegli un giorno futuro")
}

func checkDuration(minutes int) error {
	if minutes < 5 || minutes > 720 {
		return engine.OutOfRange("duration", 5, 720, "la durata va da 5 a 720 minuti")
	}
	return nil
}

func checkCapacity(b *Body, seats int) error {
	if !b.Bookable {
		return engine.InvalidCode("validation.agenda.not_bookable", "capacity", "l'organo non è prenotabile: attiva «Prenotabile» nelle sue impostazioni")
	}
	if seats < 1 || seats > 50 {
		return engine.OutOfRange("capacity", 1, 50, "i posti vanno da 1 a 50")
	}
	return nil
}

// calendarDates calcola le date e segna feste e sedute già presenti. I giorni si contano nel fuso
// dell'organizzazione: una serie alle 10 resta alle 10 anche dopo il cambio dell'ora.
func (s *Service) calendarDates(ctx context.Context, tx pgx.Tx, b *Body, in CalendarInput, at time.Time) (*CalendarCreated, error) {
	res := &CalendarCreated{Meetings: []string{}, Dates: []CalendarDate{}}
	q := govsql.New(tx)
	day, hour, err := localDay(ctx, tx, at)
	if err != nil {
		return nil, err
	}
	first, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return nil, err
	}
	days := []time.Time{first}
	if in.Repeat != nil {
		if days, err = in.Repeat.days(first); err != nil {
			return nil, err
		}
	}
	cal := orgCalendar(ctx, tx)
	for i, d := range days {
		cd := CalendarDate{At: at}
		if i > 0 {
			if cd.At, err = q.WindowAt(ctx, govsql.WindowAtParams{Day: d.Format(time.DateOnly), Hhmm: hour}); err != nil {
				return nil, err
			}
		}
		cd.IsHoliday, cd.Holiday = holidayOn(cal, d)
		if cd.Taken, err = q.SessionClash(ctx, govsql.SessionClashParams{BodyID: b.ID, At: cd.At, ExceptIds: []string{}}); err != nil {
			return nil, err
		}
		switch {
		case cd.Taken:
			res.Existing++
		case cd.IsHoliday && in.SkipHolidays:
			res.Skipped++
		}
		res.Dates = append(res.Dates, cd)
	}
	return res, nil
}

// orgCalendar è il calendario dei giorni lavorativi dell'organizzazione; nil se non si legge.
func orgCalendar(ctx context.Context, tx pgx.Tx) *calendar.Calendar {
	set, err := calendar.Load(ctx, tx)
	if err != nil {
		return nil
	}
	return set.Default()
}

func holidayOn(cal *calendar.Calendar, d time.Time) (bool, string) {
	if cal == nil || !cal.Holiday(d) {
		return false, ""
	}
	_, name := cal.Why(d)
	return true, name
}

// newSession è una seduta da scrivere.
type newSession struct {
	at                    time.Time
	title, location, link string
	duration, capacity    *int
	series                string // vuoto = seduta singola
	propose               bool   // le richieste in attesa di una decisione vanno all'ordine del giorno
}

// insertSession scrive la seduta con la fotografia dei membri e dice quante richieste in attesa ha iscritto.
func (s *Service) insertSession(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *Body, n newSession) (string, int, error) {
	if strings.TrimSpace(n.title) == "" {
		n.title = "Seduta del " + b.Name
	}
	id := db.NewID()
	q := govsql.New(tx)
	if err := q.InsertMeeting(ctx, govsql.InsertMeetingParams{ID: id, BodyID: b.ID, ScheduledAt: n.at, Title: n.title, Location: n.location,
		Link: n.link, CreatedBy: sqlval.OptionalString(actor.MemberID), DurationMinutes: int32Of(n.duration), Capacity: int32Of(n.capacity),
		SeriesID: sqlval.OptionalString(n.series)}); err != nil {
		return "", 0, err
	}
	if err := q.SeedAttendance(ctx, govsql.SeedAttendanceParams{MeetingID: id, BodyID: b.ID}); err != nil {
		return "", 0, err
	}
	if !n.propose {
		return id, 0, nil
	}
	ps, err := proposals(ctx, tx, b.ID, id)
	if err != nil {
		return "", 0, err
	}
	for _, p := range ps {
		if err := s.addItem(ctx, tx, actor, id, b.Name, n.at, p.ElementID, true, PurposeDecision); err != nil {
			return "", 0, err
		}
	}
	return id, len(ps), nil
}

// int32Of porta un intero già validato alla colonna; nil resta nil.
func int32Of(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v)
	return &n
}

func intOf(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func (s *Service) auditCreated(ctx context.Context, tx pgx.Tx, actor engine.Actor, bodyID, id string, at time.Time, proposed int) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.create", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			BodyID        string    `json:"body_id"`
			ScheduledAt   time.Time `json:"scheduled_at"`
			ProposedItems int       `json:"proposed_items"`
		}{bodyID, at, proposed})
}
