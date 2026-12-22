package incidents

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Notifiche normative

// Notification è una notifica normativa di un incidente.
type Notification struct {
	ID          string     `json:"id"`
	IncidentID  string     `json:"incident_id"`
	IncidentKey string     `json:"incident_key"`
	Incident    string     `json:"incident"`
	SchemeKey   string     `json:"scheme_key"`
	SchemeName  string     `json:"scheme_name"`
	StageKey    string     `json:"stage_key"`
	StageName   string     `json:"stage_name"`
	Ordinal     int        `json:"ordinal"`
	Status      string     `json:"status"`
	DueAt       *time.Time `json:"due_at"`
	Content     string     `json:"content"`
	Hint        string     `json:"hint"`
	Reference   *string    `json:"reference"`
	Channel     *string    `json:"channel"`
	Note        *string    `json:"note"`
	SubmittedAt *time.Time `json:"submitted_at"`
	SubmittedBy *string    `json:"submitted_by"`
	// Seconds: secondi alla scadenza (negativi = scaduta), al momento della lettura.
	Seconds *int64 `json:"seconds_left"`
	rule    *config.Stage
}

func notificationsOf(ctx context.Context, tx pgx.Tx, incidentID string) ([]Notification, error) {
	return notificationsAt(ctx, tx, incidentID, time.Now())
}

// notificationsAt legge le notifiche dell'incidente e ne calcola i secondi mancanti rispetto a now.
func notificationsAt(ctx context.Context, tx pgx.Tx, incidentID string, now time.Time) ([]Notification, error) {
	rows, err := incidentsql.New(tx).NotificationsOfIncident(ctx, incidentID)
	if err != nil {
		return nil, err
	}
	return NotificationsFrom(rows, now)
}

// Notification legge una notifica normativa, con il blocco della riga se richiesto.
func (s *Service) Notification(ctx context.Context, tx pgx.Tx, id string, lock bool) (*Notification, error) {
	q := incidentsql.New(tx)
	var rec incidentsql.GetNotificationRow
	var err error
	if lock {
		var locked incidentsql.LockNotificationRow
		locked, err = q.LockNotification(ctx, id)
		rec = incidentsql.GetNotificationRow(locked)
	} else {
		rec, err = q.GetNotification(ctx, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	n, err := notificationRecord(rec).notification(s.NowUTC())
	return &n, err
}

// NotificationInput modifica una notifica: contenuto (bozza), invio registrato, non dovuta.
type NotificationInput struct {
	Content     *string `json:"content"`
	SubmittedAt *string `json:"submitted_at"`
	Reference   *string `json:"reference"`
	Channel     *string `json:"channel"`
	Note        *string `json:"note"`
}

// SaveDraft salva il contenuto della notifica come bozza (incident.manage). Se la notifica ha
// già una storia di bozze (iniziata da una bozza dell'assistente, notification_drafts.go), anche
// questa diventa una versione, scritta dalla persona.
func (s *Service) SaveDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationInput) (*Notification, error) {
	n, err := s.SaveDraftNow(ctx, tx, actor, id, in)
	if err != nil {
		return nil, err
	}
	if ok, err := hasDraftVersions(ctx, tx, n.ID); err != nil {
		return nil, err
	} else if ok {
		if _, err := s.AddDraftVersion(ctx, tx, actor, n, nil, DraftByPerson); err != nil {
			return nil, err
		}
	}
	return n, nil
}

// SaveDraftNow salva la bozza della notifica nella transazione data.
func (s *Service) SaveDraftNow(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationInput) (*Notification, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.Notification(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if n.Status == "submitted" {
		return nil, engine.InvalidCode("validation.risk.notification_sent_locked", "status", "la notifica è già stata inviata: il contenuto resta quello inviato")
	}
	content := strings.TrimSpace(sqlval.Deref(in.Content))
	if len(content) > 50000 {
		return nil, engine.InvalidCode("validation.risk.text_too_long", "content", "contenuto troppo lungo")
	}
	if err := incidentsql.New(tx).SaveNotificationDraft(ctx, incidentsql.SaveNotificationDraftParams{ID: n.ID, Content: content}); err != nil {
		return nil, err
	}
	if err := AuditedPayload(ctx, tx, actor, "regulatory_notification.draft", "regulatory_notification", n.ID, NotificationAudit{Incident: n.IncidentID, Stage: n.StageKey}); err != nil {
		return nil, err
	}
	return s.Notification(ctx, tx, n.ID, false)
}

// Submit registra l'invio fatto fuori da Regia (incident.manage): data e ora, riferimento
// (protocollo), canale. Le scadenze delle tappe successive partono da qui.
func (s *Service) Submit(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationInput) (*Notification, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.Notification(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if n.Status == "submitted" {
		return nil, engine.InvalidCode("validation.risk.send_already_recorded", "status", "invio già registrato")
	}
	at, err := ParseTime("submitted_at", sqlval.Deref(in.SubmittedAt))
	if err != nil {
		return nil, err
	}
	if at == nil {
		t := s.NowUTC()
		at = &t
	}
	if at.After(s.NowUTC().Add(5 * time.Minute)) {
		return nil, engine.InvalidCode("validation.risk.sent_future", "submitted_at", "l'invio non può essere nel futuro")
	}
	content := n.Content
	if in.Content != nil {
		content = strings.TrimSpace(*in.Content)
	}
	if content == "" {
		return nil, engine.InvalidCode("validation.risk.content_before_send", "content", "scrivi il contenuto inviato prima di registrare l'invio")
	}
	ref, ch := strings.TrimSpace(sqlval.Deref(in.Reference)), strings.TrimSpace(sqlval.Deref(in.Channel))
	if len(ref) > 200 || len(ch) > 200 {
		return nil, engine.InvalidCode("validation.risk.reference_channel_too_long", "reference", "riferimento o canale troppo lunghi")
	}
	if err := incidentsql.New(tx).SubmitNotification(ctx, incidentsql.SubmitNotificationParams{ID: n.ID, Content: content, SubmittedAt: at,
		SubmittedBy: OptionalMember(actor.MemberID), Reference: ref, Channel: ch, Note: strings.TrimSpace(sqlval.Deref(in.Note))}); err != nil {
		return nil, err
	}
	late := ""
	if n.DueAt != nil && at.After(*n.DueAt) {
		late = " (oltre la scadenza)"
	}
	text := fmt.Sprintf("%s · %s inviata%s", n.SchemeName, n.StageName, late)
	if ref != "" {
		text += ", riferimento " + ref
	}
	if err := AddEvent(ctx, tx, actor, n.IncidentID, *at, "notification", text, true); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, n.IncidentID, actor.MemberID, "notification", "submitted", NotificationStage{Scheme: n.SchemeName, Stage: n.StageName}, nil); err != nil {
		return nil, err
	}
	if err := s.RecomputeDue(ctx, tx, n.IncidentID); err != nil {
		return nil, err
	}
	if err := AuditedPayload(ctx, tx, actor, "regulatory_notification.submit", "regulatory_notification", n.ID,
		submitAudit{NotificationAudit{Incident: n.IncidentID, Stage: n.StageKey}, late != ""}); err != nil {
		return nil, err
	}
	return s.Notification(ctx, tx, n.ID, false)
}

// NotRequired dichiara la notifica non dovuta, con la motivazione (incident.manage).
func (s *Service) NotRequired(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in NotificationInput) (*Notification, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.Notification(ctx, tx, id, true)
	if err != nil {
		return nil, err
	}
	if n.Status == "submitted" {
		return nil, engine.InvalidCode("validation.risk.notification_already_sent", "status", "la notifica è già stata inviata")
	}
	note := strings.TrimSpace(sqlval.Deref(in.Note))
	if note == "" || len(note) > 2000 {
		return nil, engine.InvalidCode("validation.risk.waive_reason", "note", "spiega perché la notifica non è dovuta")
	}
	if err := incidentsql.New(tx).WaiveNotification(ctx, incidentsql.WaiveNotificationParams{ID: n.ID, Note: &note}); err != nil {
		return nil, err
	}
	if err := AddEvent(ctx, tx, actor, n.IncidentID, s.NowUTC(), "notification", n.SchemeName+" · "+n.StageName+": non dovuta. "+note, true); err != nil {
		return nil, err
	}
	if err := AuditedPayload(ctx, tx, actor, "regulatory_notification.not_required", "regulatory_notification", n.ID, NotificationAudit{Incident: n.IncidentID, Stage: n.StageKey}); err != nil {
		return nil, err
	}
	return s.Notification(ctx, tx, n.ID, false)
}

// OpenNotificationsFor è OpenNotifications per una persona: serve la lettura degli incidenti (incident.read).
func (s *Service) OpenNotificationsFor(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Notification, error) {
	if err := core.RequireType(actor, core.IncidentType); err != nil {
		return nil, err
	}
	return s.OpenNotifications(ctx, tx)
}

// OpenNotifications elenca le notifiche da inviare di tutti gli incidenti, per scadenza.
func (s *Service) OpenNotifications(ctx context.Context, tx pgx.Tx) ([]Notification, error) {
	rows, err := incidentsql.New(tx).OpenNotifications(ctx)
	if err != nil {
		return nil, err
	}
	return NotificationsFrom(rows, s.NowUTC())
}
