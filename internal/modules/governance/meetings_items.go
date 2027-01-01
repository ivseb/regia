package governance

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/audit"
)

// AddItem iscrive un elemento all'ordine del giorno, per una decisione.
func (s *Service) AddItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref string) (*Meeting, error) {
	return s.AddItemFor(ctx, tx, actor, id, ref, PurposeDecision)
}

// AddItemFor iscrive un elemento all'ordine del giorno con lo scopo indicato (vuoto = decisione).
func (s *Service) AddItemFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref, purpose string) (*Meeting, error) {
	if purpose == "" {
		purpose = PurposeDecision
	}
	if !ValidPurpose(purpose) {
		return nil, engine.InvalidValue("purpose", "scopo del punto non valido")
	}
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted || m.Status == Cancelled {
		return nil, engine.InvalidParams("validation.governance.agenda_closed", "status", map[string]any{"status": StatusNames[m.Status]}, "la seduta è %s: l'ordine del giorno è chiuso", StatusNames[m.Status])
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	exists, err := govsql.New(tx).ElementOnAgenda(ctx, govsql.ElementOnAgendaParams{MeetingID: id, ElementID: el.ID})
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, engine.InvalidParams("validation.governance.agenda_item_present", "element", map[string]any{"key": el.Key}, "%s è già all'ordine del giorno", el.Key)
	}
	if err := s.addItem(ctx, tx, actor, id, m.Body, m.ScheduledAt, el.ID, false, purpose); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.item_add", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		ElementID string `json:"element_id"`
		Purpose   string `json:"purpose"`
	}{el.ID, purpose}); err != nil {
		return nil, err
	}
	// A seduta già convocata i membri sanno che l'ordine del giorno è cambiato; prima della convocazione
	// lo leggeranno nella convocazione stessa.
	notified := 0
	if m.Status == Convened {
		day, hour, err := localDay(ctx, tx, m.ScheduledAt)
		if err != nil {
			return nil, err
		}
		got, err := notify.MeetingChanged(ctx, tx, notify.MeetingNotice{Event: "agenda_added", MeetingID: id, ActorID: actor.MemberID, Body: m.Body,
			Title: m.Title, Date: day, Time: hour, Location: m.Location, Link: m.Link, Item: el.Key + " " + el.Title})
		if err != nil {
			return nil, err
		}
		notified = len(got)
	}
	out, err := s.Meeting(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	out.Notified = notified
	return out, nil
}

// RemoveItem toglie un punto non ancora deciso.
func (s *Service) RemoveItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, ref, reason string) (*Meeting, error) {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) > 500 {
		return nil, engine.TooLong("reason", 500, "motivazione troppo lunga")
	}
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if m.Status == Minuted {
		return nil, engine.InvalidCode("validation.governance.agenda_minuted", "status", "la seduta è verbalizzata: l'ordine del giorno non cambia più")
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	removed, err := govsql.New(tx).RemoveUndecidedItem(ctx, govsql.RemoveUndecidedItemParams{MeetingID: id, ElementID: el.ID})
	if err != nil {
		return nil, err
	}
	if removed == 0 {
		return nil, engine.InvalidParams("validation.governance.agenda_item_missing", "element", map[string]any{"key": el.Key}, "%s non è all'ordine del giorno o è già stato deciso", el.Key)
	}
	if err := s.bookingRemoved(ctx, tx, actor, m, el.ID, reason); err != nil { // un punto prenotato tolto annulla la prenotazione
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.item_remove", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		ElementID string `json:"element_id"`
		Reason    string `json:"reason,omitempty"`
	}{el.ID, reason}); err != nil {
		return nil, err
	}
	return s.Meeting(ctx, tx, actor, id)
}

// Presence è la presenza di un membro.
type Presence struct {
	MemberID string `json:"member_id"`
	Present  bool   `json:"present"`
}

// SetAttendance registra presenti e assenti (convocata o svolta).
func (s *Service) SetAttendance(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, list []Presence) (*Meeting, error) {
	m, err := s.head(ctx, tx, actor, id, true)
	if err != nil {
		return nil, err
	}
	if !m.CanManage {
		return nil, engine.ErrForbidden
	}
	if m.Status != Convened && m.Status != Held && m.Status != Planned {
		return nil, engine.InvalidParams("validation.governance.attendance_locked", "status", map[string]any{"status": StatusNames[m.Status]}, "la seduta è %s: le presenze non si cambiano più", StatusNames[m.Status])
	}
	for _, p := range list {
		n, err := govsql.New(tx).SetPresence(ctx, govsql.SetPresenceParams{MeetingID: id, MemberID: p.MemberID, Present: p.Present})
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, engine.InvalidCode("validation.governance.attendee_not_member", "attendance", "il membro non fa parte dell'organo")
		}
	}
	if err := s.fill(ctx, tx, m); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "governance.meeting.attendance", EntityType: "meeting", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		struct {
			Present  int  `json:"present"`
			Required int  `json:"required"`
			Reached  bool `json:"reached"`
		}{m.Quorum.Present, m.Quorum.Required, m.Quorum.Reached}); err != nil {
		return nil, err
	}
	return m, nil
}
