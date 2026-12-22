package governance

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
)

// meetingFact è il fatto che compare nella storia dell'elemento prenotato, annullato o tolto dall'ordine del giorno.
type meetingFact struct {
	MeetingID   string    `json:"meeting_id"`
	Body        string    `json:"body"`
	ScheduledAt time.Time `json:"scheduled_at"`
}

// checkFiles: gli allegati scelti sono dell'elemento e non rimossi.
func (s *Service) checkFiles(ctx context.Context, tx pgx.Tx, elementID string, list []string) ([]string, error) {
	seen := map[string]bool{}
	ids := []string{}
	for _, a := range list {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" || seen[a] {
			continue
		}
		if !uuidRe.MatchString(a) {
			return nil, engine.InvalidCode("validation.agenda.attachment_invalid", "attachment_ids", "un allegato scelto non è dell'iniziativa")
		}
		seen[a] = true
		ids = append(ids, a)
	}
	if len(ids) == 0 {
		return ids, nil
	}
	n, err := govsql.New(tx).CountElementAttachments(ctx, govsql.CountElementAttachmentsParams{ElementID: elementID, Ids: ids})
	if err != nil {
		return nil, err
	}
	if int(n) != len(ids) {
		return nil, engine.InvalidCode("validation.agenda.attachment_invalid", "attachment_ids", "un allegato scelto non è dell'iniziativa")
	}
	return ids, nil
}

func (s *Service) oneBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Booking, error) {
	rows, err := govsql.New(tx).BookingByID(ctx, id)
	if err != nil {
		return nil, err
	}
	list := make([]Booking, len(rows))
	for i, r := range rows {
		list[i] = newBooking(r)
	}
	if list, err = s.completeBookings(ctx, tx, actor, list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// auditBooking scrive nel registro un fatto della prenotazione; payload è la struct del fatto.
func (s *Service) auditBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "meeting_booking", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// officerIDs sono presidente e segretario dell'organo.
func officerIDs(ctx context.Context, tx pgx.Tx, bodyID string) ([]string, error) {
	return govsql.New(tx).OfficerIDs(ctx, bodyID)
}

// notifyBooking avvisa le persone indicate di un fatto della prenotazione. date è il giorno della finestra
// (o, per le promesse e i solleciti, della data promessa, già in AAAA-MM-GG in extra).
func (s *Service) notifyBooking(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, event string, members []string, meetingID, body string, at time.Time, reason string) error {
	day, hour, err := localDay(ctx, tx, at)
	if err != nil {
		return err
	}
	p := bookingNotice{Event: event, MeetingID: meetingID, Body: body, Date: day, Time: &hour, Reason: reason}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: elementID, ActorID: actor.MemberID, Members: members}, p)
	return err
}

// bookingNotice è il contenuto degli avvisi sulla prenotazione. Time e Before ci sono solo quando servono: la data
// promessa dell'esito non ha un'ora.
type bookingNotice struct {
	Event     string  `json:"event"`
	MeetingID string  `json:"meeting_id"`
	Body      string  `json:"body"`
	Date      string  `json:"date"`
	Time      *string `json:"time,omitempty"`
	Before    *string `json:"before,omitempty"`
	Reason    string  `json:"reason,omitempty"`
}

// notifyDate è notifyBooking con una data già scritta (la data promessa dell'esito); clock e before servono
// allo spostamento di una finestra.
func notifyDate(ctx context.Context, tx pgx.Tx, actorID, elementID, event string, members []string, meetingID, body, date string, clock, before *string) error {
	p := bookingNotice{Event: event, MeetingID: meetingID, Body: body, Date: date, Time: clock, Before: before}
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindMeeting, ElementID: elementID, ActorID: actorID, Members: members}, p)
	return err
}
