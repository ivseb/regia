package notices

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/sqlval"
)

// Correggere una notifica normativa già registrata. Il motivo è obbligatorio; l'invio di
// origine non si perde: la riga della timeline «inviata il …» resta com'è e ne nasce una nuova
// con i valori di prima e di dopo; l'audit porta gli stessi valori. Stesso permesso di chi
// registra l'invio (incident.manage).

// NotificationFix: data e ora, protocollo e canale corretti di un invio, con il motivo.
type NotificationFix struct {
	SubmittedAt *string `json:"submitted_at"`
	Reference   *string `json:"reference"`
	Channel     *string `json:"channel"`
	Reason      string  `json:"reason"`
}

func fixReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", engine.InvalidCode("validation.risk.fix_reason", "reason", "spiega perché si corregge: resta nella storia")
	}
	if len(reason) > 2000 {
		return "", engine.InvalidCode("validation.risk.text_too_long", "reason", "motivo troppo lungo")
	}
	return reason, nil
}

func shownAt(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return t.UTC().Format("2006-01-02 15:04") + " UTC"
}

func orDash(s *string) string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return "—"
	}
	return *s
}

// fixedSubmission ricava data, protocollo e canale corretti e rifiuta date future, testi troppo lunghi o nessuna modifica.
func (s *Service) fixedSubmission(n *incidents.Notification, in NotificationFix) (*time.Time, *string, *string, error) {
	at := n.SubmittedAt
	if in.SubmittedAt != nil {
		t, err := incidents.ParseTime("submitted_at", *in.SubmittedAt)
		if err != nil {
			return nil, nil, nil, err
		}
		if t != nil {
			at = t
		}
	}
	if at != nil && at.After(s.NowUTC().Add(5*time.Minute)) {
		return nil, nil, nil, engine.InvalidCode("validation.risk.sent_future", "submitted_at", "l'invio non può essere nel futuro")
	}
	ref, ch := n.Reference, n.Channel
	if in.Reference != nil {
		v := strings.TrimSpace(*in.Reference)
		ref = &v
	}
	if in.Channel != nil {
		v := strings.TrimSpace(*in.Channel)
		ch = &v
	}
	if len(sqlval.Deref(ref)) > 200 || len(sqlval.Deref(ch)) > 200 {
		return nil, nil, nil, engine.InvalidCode("validation.risk.reference_channel_too_long", "reference", "riferimento o canale troppo lunghi")
	}
	same := (at == nil && n.SubmittedAt == nil || at != nil && n.SubmittedAt != nil && at.Equal(*n.SubmittedAt)) &&
		strings.TrimSpace(sqlval.Deref(ref)) == strings.TrimSpace(sqlval.Deref(n.Reference)) && strings.TrimSpace(sqlval.Deref(ch)) == strings.TrimSpace(sqlval.Deref(n.Channel))
	if same {
		return nil, nil, nil, engine.InvalidCode("validation.risk.fix_nothing", "submitted_at", "non è cambiato niente: modifica la data, il protocollo o il canale")
	}
	return at, ref, ch, nil
}

// CorrectSubmission corregge data, protocollo e canale di un invio già registrato.
func (s *Service) CorrectSubmission(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationFix) (*incidents.Notification, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.Notification(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if n.Status != "submitted" {
		return nil, engine.InvalidCode("validation.risk.fix_not_sent", "status", "si corregge solo un invio già registrato")
	}
	reason, err := fixReason(in.Reason)
	if err != nil {
		return nil, err
	}
	at, ref, ch, err := s.fixedSubmission(n, in)
	if err != nil {
		return nil, err
	}
	if err := incidentsql.New(tx).CorrectNotification(ctx, incidentsql.CorrectNotificationParams{ID: n.ID, SubmittedAt: at,
		Reference: strings.TrimSpace(sqlval.Deref(ref)), Channel: strings.TrimSpace(sqlval.Deref(ch))}); err != nil {
		return nil, err
	}
	text := fmt.Sprintf("%s · %s: invio corretto. Prima: %s, protocollo %s, canale %s. Ora: %s, protocollo %s, canale %s. Motivo: %s",
		n.SchemeName, n.StageName, shownAt(n.SubmittedAt), orDash(n.Reference), orDash(n.Channel), shownAt(at), orDash(ref), orDash(ch), reason)
	if err := incidents.AddEvent(ctx, tx, actor, n.IncidentID, s.NowUTC(), "notification", text, true); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, n.IncidentID, actor.MemberID, "notification", "corrected", incidents.NotificationStage{Scheme: n.SchemeName, Stage: n.StageName}, nil); err != nil {
		return nil, err
	}
	// Le scadenze delle tappe successive partono dalla data dell'invio: si ricalcolano.
	if err := s.RecomputeDue(ctx, tx, n.IncidentID); err != nil {
		return nil, err
	}
	if err := incidents.AuditedPayload(ctx, tx, actor, "regulatory_notification.correct", "regulatory_notification", n.ID, incidents.CorrectAudit{
		NotificationAudit: incidents.NotificationAudit{Incident: n.IncidentID, Stage: n.StageKey}, Reason: reason,
		Before: incidents.SubmissionSnapshot{SubmittedAt: n.SubmittedAt, Reference: n.Reference, Channel: n.Channel},
		After:  incidents.SubmissionSnapshot{SubmittedAt: at, Reference: ref, Channel: ch}}); err != nil {
		return nil, err
	}
	return s.Notification(ctx, tx, n.ID, false)
}

// ReopenNotRequired riporta una notifica dichiarata «non dovuta» tra quelle da fare.
func (s *Service) ReopenNotRequired(ctx context.Context, tx pgx.Tx, actor engine.Actor, id, reason string) (*incidents.Notification, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.Notification(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if n.Status != "not_required" {
		return nil, engine.InvalidCode("validation.risk.reopen_not_waived", "status", "si torna indietro solo da una notifica dichiarata non dovuta")
	}
	reason, err = fixReason(reason)
	if err != nil {
		return nil, err
	}
	status := "pending"
	if strings.TrimSpace(n.Content) != "" {
		status = "draft"
	}
	if err := incidentsql.New(tx).ReopenNotification(ctx, incidentsql.ReopenNotificationParams{ID: n.ID, Status: status}); err != nil {
		return nil, err
	}
	text := fmt.Sprintf("%s · %s: la notifica torna da fare (era dichiarata non dovuta: %s). Motivo: %s", n.SchemeName, n.StageName, orDash(n.Note), reason)
	if err := incidents.AddEvent(ctx, tx, actor, n.IncidentID, s.NowUTC(), "notification", text, true); err != nil {
		return nil, err
	}
	if err := s.RecomputeDue(ctx, tx, n.IncidentID); err != nil {
		return nil, err
	}
	if err := incidents.AuditedPayload(ctx, tx, actor, "regulatory_notification.reopen", "regulatory_notification", n.ID,
		incidents.ReopenAudit{NotificationAudit: incidents.NotificationAudit{Incident: n.IncidentID, Stage: n.StageKey}, Reason: reason, WasNotRequiredNote: sqlval.Deref(n.Note)}); err != nil {
		return nil, err
	}
	return s.Notification(ctx, tx, n.ID, false)
}
