package governance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// CancelBooking annulla la prenotazione prima della seduta: il punto esce dall'ordine del giorno se non è
// deciso. Lo può fare chi ha prenotato, chi può portare l'elemento, il presidente, il segretario e il governo.
func (s *Service) CancelBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, bookingID, reason string) (*Booking, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(meetingID) || !uuidRe.MatchString(bookingID) {
		return nil, engine.ErrNotFound
	}
	q := govsql.New(tx)
	bk, err := q.LockBookingForCancel(ctx, govsql.LockBookingForCancelParams{ID: bookingID, MeetingID: meetingID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	elID, status, mStatus, bodyID, body := bk.ElementID, bk.Status, bk.MeetingStatus, bk.BodyID, bk.Body
	bookedBy, chair, secretary, at := bk.BookedBy, bk.ChairID, bk.SecretaryID, bk.ScheduledAt
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 500 {
		return nil, engine.TooLong("reason", 500, "motivazione troppo lunga")
	}
	mine := bookedBy != nil && *bookedBy == actor.MemberID
	if err := s.requireCancelRight(ctx, tx, actor, mine, elID, chair, secretary); err != nil {
		return nil, err
	}
	if status != BookingBooked || (mStatus != Planned && mStatus != Convened) {
		return nil, engine.InvalidCode("validation.agenda.booking_locked", "booking", "la prenotazione non si annulla più: la seduta si è già tenuta")
	}
	if err := q.DeleteUndecidedItem(ctx, govsql.DeleteUndecidedItemParams{MeetingID: meetingID, ElementID: elID}); err != nil {
		return nil, err
	}
	if err := q.CancelBooking(ctx, govsql.CancelBookingParams{ID: bookingID, CancelledBy: sqlval.OptionalString(actor.MemberID), Reason: sqlval.OptionalString(reason)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, elID, actor.MemberID, "booking", "cancel", meetingFact{MeetingID: meetingID, Body: body, ScheduledAt: at}, nil); err != nil {
		return nil, err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", bookingID, struct {
		MeetingID string `json:"meeting_id"`
		ElementID string `json:"element_id"`
	}{meetingID, elID}); err != nil {
		return nil, err
	}
	if err := s.notifyCancelled(ctx, tx, actor, mine, bookedBy, bodyID, elID, meetingID, body, at, reason); err != nil {
		return nil, err
	}
	return s.oneBooking(ctx, tx, actor, bookingID)
}

// requireCancelRight lascia annullare a chi ha prenotato, ai responsabili dell'organo, al governo e a chi può portare l'elemento.
func (s *Service) requireCancelRight(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine bool, elID string, chair, secretary *string) error {
	officer := (chair != nil && *chair == actor.MemberID) || (secretary != nil && *secretary == actor.MemberID)
	allowed := mine || officer || actor.Has(rbac.PortfolioAdmin) || engine.ActsAsAdmin(actor)
	if !allowed {
		el, err := s.eng.Get(ctx, tx, actor, elID)
		if err != nil {
			return err
		}
		if allowed, err = canBook(ctx, tx, actor, el); err != nil {
			return err
		}
	}
	if !allowed {
		return engine.ErrForbidden
	}
	return nil
}

// notifyCancelled avvisa l'altra parte: chi ha prenotato se annulla un altro, altrimenti presidente e segretario.
func (s *Service) notifyCancelled(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine bool, bookedBy *string, bodyID, elID, meetingID, body string, at time.Time, reason string) error {
	who := []string{}
	if mine {
		who, _ = officerIDs(ctx, tx, bodyID)
	} else if bookedBy != nil {
		who = []string{*bookedBy}
	}
	return s.notifyBooking(ctx, tx, actor, elID, "booking_cancelled", who, meetingID, body, at, reason)
}

// bookingsOnStatus: le prenotazioni seguono lo stato della seduta. Convocata o svolta: i punti prenotati
// passano in testa all'ordine del giorno, nell'ordine di prenotazione. Svolta: da qui si promette e si
// consegna l'esito. Annullata: le prenotazioni cadono e chi le aveva fatte lo sa.
func (s *Service) bookingsOnStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, to, reason string) error {
	q := govsql.New(tx)
	switch to {
	case Convened, Held:
		if err := q.ReorderBookedItems(ctx, m.ID); err != nil {
			return err
		}
		if to == Held {
			return q.HoldBookings(ctx, m.ID)
		}
	case Cancelled:
		list, err := q.CancelWindowBookings(ctx, govsql.CancelWindowBookingsParams{MeetingID: m.ID, CancelledBy: sqlval.OptionalString(actor.MemberID), Reason: sqlval.OptionalString(reason)})
		if err != nil {
			return err
		}
		for _, g := range list {
			if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", g.ID, struct {
				MeetingID       string `json:"meeting_id"`
				ElementID       string `json:"element_id"`
				WindowCancelled bool   `json:"window_cancelled"`
			}{m.ID, g.ElementID, true}); err != nil {
				return err
			}
			if g.BookedBy != nil {
				if err := s.notifyBooking(ctx, tx, actor, g.ElementID, "window_cancelled", []string{*g.BookedBy}, m.ID, m.Body, m.ScheduledAt, reason); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// bookingRemoved: un punto prenotato è stato tolto dall'ordine del giorno: la prenotazione si annulla e lo
// sa chi l'aveva fatta, con il motivo se chi l'ha tolto l'ha scritto.
func (s *Service) bookingRemoved(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, elementID, reason string) error {
	removed, err := govsql.New(tx).RemoveBookedItem(ctx, govsql.RemoveBookedItemParams{MeetingID: m.ID, ElementID: elementID, CancelledBy: sqlval.OptionalString(actor.MemberID),
		Reason: sqlval.OptionalString(reason)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	id, by := removed.ID, removed.BookedBy
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "booking", "removed", meetingFact{MeetingID: m.ID, Body: m.Body, ScheduledAt: m.ScheduledAt}, nil); err != nil {
		return err
	}
	if err := s.auditBooking(ctx, tx, actor, "governance.booking.cancel", id, struct {
		MeetingID         string `json:"meeting_id"`
		ElementID         string `json:"element_id"`
		RemovedFromAgenda bool   `json:"removed_from_agenda"`
	}{m.ID, elementID, true}); err != nil {
		return err
	}
	if by == nil {
		return nil
	}
	return s.notifyBooking(ctx, tx, actor, elementID, "booking_removed", []string{*by}, m.ID, m.Body, m.ScheduledAt, reason)
}
