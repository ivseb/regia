package governance

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// SetStatus convoca, segna come svolta o annulla la seduta. Per annullarla serve la motivazione:
// resta nella seduta, nella storia delle richieste all'ordine del giorno e nell'audit.
func (s *Service) SetStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, to, reason string) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if err := s.setStatus(ctx, tx, actor, m, to, reason, false); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// canPass dice se chi agisce può portare la seduta in quello stato: annullare è gestire il
// calendario, tutto il resto spetta a chi conduce la seduta.
func canPass(m *Meeting, to string) error {
	if !m.CanManage && (to != Cancelled || !m.CanSchedule) {
		return engine.ErrForbidden
	}
	if to == Minuted {
		return engine.InvalidCode("validation.governance.minutes_via_approval", "status", "la seduta diventa verbalizzata approvando il verbale")
	}
	if !slices.Contains(transitions[m.Status], to) {
		return engine.InvalidValue("status", "passaggio non ammesso: da %s a %s", StatusNames[m.Status], or(StatusNames[to], to))
	}
	return nil
}

// setStatus cambia lo stato di una seduta già letta. Con quiet i partecipanti li avvisa chi chiama, una volta per
// tutta la serie. Annullare spetta anche ai membri che gestiscono il calendario; convocare e iniziare no.
func (s *Service) setStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, to, reason string, quiet bool) error {
	id := m.ID
	if err := canPass(m, to); err != nil {
		return err
	}
	reason, err := cancelReason(to, reason)
	if err != nil {
		return err
	}
	if m.Status == Planned && (to == Convened || to == Held) {
		// I membri effettivi si ricalcolano alla convocazione: i gruppi possono essere cambiati
		// dopo la creazione della seduta. Le presenze già segnate restano.
		if err := refreshAttendance(ctx, tx, id, m.BodyID); err != nil {
			return err
		}
		// Regia compone l'ordine del giorno (ordine del giorno automatico dell'organo): idempotente.
		if _, err := s.composeAgenda(ctx, tx, actor, m); err != nil {
			return err
		}
	}
	q := govsql.New(tx)
	if err := q.SetMeetingStatus(ctx, govsql.SetMeetingStatusParams{ID: id, Status: to, Reason: sqlval.OptionalString(reason),
		CancelledBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	// Chi inizia la seduta c'è: se siede nell'organo risulta presente,
	// senza doversi segnare a mano prima di contare il quorum.
	if to == Held && actor.MemberID != "" {
		if err := q.MarkPresent(ctx, govsql.MarkPresentParams{MeetingID: id, MemberID: actor.MemberID}); err != nil {
			return err
		}
	}
	// L'agenda prenotabile (booking.go): le prenotazioni seguono lo stato della seduta.
	if err := s.bookingsOnStatus(ctx, tx, actor, m, to, reason); err != nil {
		return err
	}
	if to == Cancelled {
		if err := s.cancelledFollowUp(ctx, tx, actor, m, reason, quiet); err != nil {
			return err
		}
	}
	payload := statusAudit{From: m.Status, To: to}
	if to == Cancelled {
		payload.Reason = reason
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.status", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return err
	}
	return nil
}

// cancelReason ripulisce la motivazione e la esige, entro il limite, solo per l'annullamento.
func cancelReason(to, reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if to == Cancelled {
		if reason == "" {
			return reason, engine.Required("reason", "scrivi perché annulli la seduta: lo leggono i partecipanti")
		}
		if len([]rune(reason)) > 2000 {
			return reason, engine.TooLong("reason", 2000, "motivazione troppo lunga")
		}
	}
	return reason, nil
}

// cancelledFollowUp avvisa le richieste all'ordine del giorno e i partecipanti di una seduta annullata.
func (s *Service) cancelledFollowUp(ctx context.Context, tx pgx.Tx, actor engine.Actor, m *Meeting, reason string, quiet bool) error {
	if err := s.agendaCancelled(ctx, tx, actor, m, reason); err != nil {
		return err
	}
	if err := s.refreshPlanned(ctx, tx, m); err != nil || quiet {
		return err
	}
	return s.notifyParticipants(ctx, tx, actor, m, "cancelled", m.ScheduledAt, m.ScheduledAt, m.Title, m.Location, m.Link, reason)
}

// refreshAttendance riallinea l'elenco dei presenti ai membri effettivi dell'organo: aggiunge
// chi è entrato, toglie chi è uscito (se non era segnato presente) e aggiorna il diritto di voto.
func refreshAttendance(ctx context.Context, tx pgx.Tx, meetingID, bodyID string) error {
	q := govsql.New(tx)
	if err := q.RefreshAttendance(ctx, govsql.RefreshAttendanceParams{MeetingID: meetingID, BodyID: bodyID}); err != nil {
		return err
	}
	return q.PruneAttendance(ctx, govsql.PruneAttendanceParams{MeetingID: meetingID, BodyID: bodyID})
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Service) addItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, meetingID, body string, at time.Time, elementID string, proposed bool, purpose string) error {
	if err := govsql.New(tx).AddItem(ctx, govsql.AddItemParams{MeetingID: meetingID, ElementID: elementID, Proposed: proposed, Purpose: purpose}); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, elementID, actor.MemberID, "meeting", "agenda",
		meetingFact{MeetingID: meetingID, Body: body, ScheduledAt: at}, nil)
}
