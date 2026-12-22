package governance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/sqlval"
)

// PromiseInput è la data entro cui l'organo darà l'esito.
type PromiseInput struct {
	PromisedAt string `json:"promised_at"` // AAAA-MM-GG
	Note       string `json:"note"`
}

// Promise dichiara entro quando l'organo darà l'esito. Lo fanno il presidente o il segretario a seduta svolta;
// chi amministra lo fa d'ufficio, con la motivazione. Si può correggere finché l'esito non è consegnato.
func (s *Service) Promise(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, bookingID string, in PromiseInput) (*Booking, error) {
	b, m, err := s.officerBooking(ctx, tx, actor, meetingID, bookingID)
	if err != nil {
		return nil, err
	}
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(in.PromisedAt))
	if err != nil {
		return nil, engine.DateInvalid("promised_at", "data non valida, formato AAAA-MM-GG")
	}
	held := m.ScheduledAt
	if m.HeldAt != nil {
		held = *m.HeldAt
	}
	hd, _, err := localDay(ctx, tx, held)
	if err != nil {
		return nil, err
	}
	if in.PromisedAt < hd {
		return nil, engine.InvalidCode("validation.agenda.promise_before", "promised_at", "la data promessa non può essere prima della seduta")
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	if m.ByAdmin {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.promise", ElementID: b.ElementID, InPlaceOf: m.Officers,
			Members: m.officers(), Reason: note, NeedReason: true, Extra: map[string]any{"meeting_id": m.ID, "body": m.Body, "promised_at": in.PromisedAt}}); err != nil {
			return nil, err
		}
	}
	// Una data nuova riapre i solleciti.
	if err := govsql.New(tx).PromiseBooking(ctx, govsql.PromiseBookingParams{ID: bookingID, PromisedAt: &day, PromisedBy: sqlval.OptionalString(actor.MemberID), Note: note}); err != nil {
		return nil, err
	}
	if err := s.syncMilestone(ctx, tx, actor, b, day); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, b.ElementID, actor.MemberID, "booking", "promise",
		struct {
			MeetingID  string `json:"meeting_id"`
			Body       string `json:"body"`
			PromisedAt string `json:"promised_at"`
		}{m.ID, m.Body, in.PromisedAt}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.promise", bookingID, struct {
		MeetingID  string `json:"meeting_id"`
		ElementID  string `json:"element_id"`
		PromisedAt string `json:"promised_at"`
	}{m.ID, b.ElementID, in.PromisedAt}); err != nil {
		return nil, err
	}
	who, err := s.bookingAudience(ctx, tx, b)
	if err != nil {
		return nil, err
	}
	if err := notifyDate(ctx, tx, actor.MemberID, b.ElementID, "promised", who, m.ID, m.Body, in.PromisedAt, nil, nil); err != nil {
		return nil, err
	}
	return s.oneBooking(ctx, tx, actor, bookingID)
}

// bookingAudience: chi aspetta l'esito, cioè chi ha prenotato e chi segue l'elemento.
func (s *Service) bookingAudience(ctx context.Context, tx pgx.Tx, b *Booking) ([]string, error) {
	return govsql.New(tx).BookingAudience(ctx, govsql.BookingAudienceParams{BookingID: b.ID, ElementID: b.ElementID})
}

// syncMilestone: se l'elemento è un progetto con un piano, la milestone «Esito <organo>» segue la data promessa.
func (s *Service) syncMilestone(ctx context.Context, tx pgx.Tx, actor engine.Actor, b *Booking, day time.Time) error {
	if s.milestones == nil || b.TypeKey != "project" {
		return nil
	}
	q := govsql.New(tx)
	existing, err := q.BookingMilestone(ctx, b.ID)
	if err != nil {
		return err
	}
	// Un punto di salvataggio: se il piano non accetta la voce (nessun piano, permessi) la promessa vale lo stesso.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	id, err := s.milestones(ctx, sp, actor, b.ElementID, existing, "Esito "+b.Body, day)
	if err != nil || id == "" {
		_ = sp.Rollback(ctx)
		return nil
	}
	if err := sp.Commit(ctx); err != nil {
		return err
	}
	return q.SetBookingMilestone(ctx, govsql.SetBookingMilestoneParams{ID: b.ID, MilestoneID: &id})
}

// DeliverInput è l'esito consegnato.
type DeliverInput struct {
	Note string `json:"note"`
	// Page: la pagina con le linee guida (chiave o id), facoltativa.
	Page string `json:"page"`
}

// Deliver consegna l'esito: chiude la scadenza. Se arriva dopo la data promessa resta segnato come in ritardo.
func (s *Service) Deliver(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, bookingID string, in DeliverInput) (*Booking, error) {
	b, m, err := s.officerBooking(ctx, tx, actor, meetingID, bookingID)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(in.Note)
	if len([]rune(note)) > 4000 {
		return nil, engine.TooLong("note", 4000, "nota troppo lunga")
	}
	var page *string
	if p := strings.TrimSpace(in.Page); p != "" {
		pe, err := s.eng.Get(ctx, tx, actor, p)
		if err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				return nil, engine.NotFound("page", "element", "pagina inesistente")
			}
			return nil, err
		}
		page = &pe.ID
	}
	if m.ByAdmin {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "meeting.deliver", ElementID: b.ElementID, InPlaceOf: m.Officers,
			Members: m.officers(), Reason: note, NeedReason: true, Extra: map[string]any{"meeting_id": m.ID, "body": m.Body}}); err != nil {
			return nil, err
		}
	}
	late, err := govsql.New(tx).DeliverBooking(ctx, govsql.DeliverBookingParams{ID: bookingID, DeliveredBy: sqlval.OptionalString(actor.MemberID), Note: note, PageID: page})
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, b.ElementID, actor.MemberID, "booking", "deliver",
		struct {
			MeetingID string `json:"meeting_id"`
			Body      string `json:"body"`
			Late      bool   `json:"late"`
		}{m.ID, m.Body, late}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.deliver", bookingID, struct {
		MeetingID string `json:"meeting_id"`
		ElementID string `json:"element_id"`
		Late      bool   `json:"late"`
	}{m.ID, b.ElementID, late}); err != nil {
		return nil, err
	}
	who, err := s.bookingAudience(ctx, tx, b)
	if err != nil {
		return nil, err
	}
	event := "delivered"
	if late {
		event = "delivered_late"
	}
	if err := notifyDate(ctx, tx, actor.MemberID, b.ElementID, event, who, m.ID, m.Body, "", nil, nil); err != nil {
		return nil, err
	}
	return s.oneBooking(ctx, tx, actor, bookingID)
}

// officerBooking legge la prenotazione e la seduta per le azioni di chi presiede: la seduta è svolta e
// l'esito non è ancora consegnato.
func (s *Service) officerBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, bookingID string) (*Booking, *Meeting, error) {
	if !uuidRe.MatchString(bookingID) {
		return nil, nil, engine.ErrNotFound
	}
	m, err := s.head(ctx, tx, actor, meetingID, true)
	if err != nil {
		return nil, nil, err
	}
	if !m.CanDecide {
		return nil, nil, engine.ErrForbidden
	}
	lock, err := govsql.New(tx).LockBookingForOfficer(ctx, govsql.LockBookingForOfficerParams{ID: bookingID, MeetingID: meetingID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if lock.Status != BookingHeld {
		return nil, nil, engine.InvalidCode("validation.agenda.promise_after", "booking", "l'esito si promette e si consegna a seduta svolta")
	}
	if lock.Delivered {
		return nil, nil, engine.InvalidCode("validation.agenda.already_delivered", "booking", "l'esito è già stato consegnato")
	}
	b, err := s.oneBooking(ctx, tx, actor, bookingID)
	return b, m, err
}

// BookingTodo è una scadenza dell'agenda per «Da fare» del presidente e del segretario.
type BookingTodo struct {
	ID        string `json:"id"`
	MeetingID string `json:"meeting_id"`
	Key       string `json:"key"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	// Kind: promise (data da dichiarare) | deliver (esito da consegnare).
	Kind string  `json:"kind"`
	Due  *string `json:"due"`
	Late bool    `json:"late"`
}

// OfficerTodos: per chi presiede o verbalizza un organo, le date da promettere e gli esiti da consegnare.
func (s *Service) OfficerTodos(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]BookingTodo, error) {
	if !engine.IsUUID(actor.MemberID) {
		return []BookingTodo{}, nil
	}
	rows, err := govsql.New(tx).OfficerTodos(ctx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]BookingTodo, len(rows))
	for i, r := range rows {
		out[i] = BookingTodo(r)
	}
	return out, nil
}
