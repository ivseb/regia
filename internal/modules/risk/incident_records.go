package risk

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/audit"
)

// Le query dell'incidente restituiscono righe con gli stessi campi ma tipi diversi per nome: queste
// conversioni le riportano a un tipo solo, così la lettura dei dati si scrive una volta.

// incidentRecord è la riga letta di un incidente.
type incidentRecord incidentsql.GetIncidentRow

func (rec incidentRecord) row() (*incidentRow, error) {
	r := &incidentRow{ID: rec.ID, Key: rec.Key, Title: rec.Title, Body: rec.BodyText, Phase: rec.Phase, PhaseCat: rec.PhaseCat,
		DetectedAt: rec.DetectedAt, ClassifiedAt: rec.ClassifiedAt, ContainedAt: rec.ContainedAt, ResolvedAt: rec.ResolvedAt,
		Major: rec.Major, ClientsAffected: rec.ClientsAffected, ClientsPct: rec.ClientsAffectedPct, DowntimeMinutes: rec.DowntimeMinutes,
		DataLoss: rec.DataLoss, EconomicCents: rec.EconomicImpactCents, MemberStates: rec.MemberStates, Reputational: rec.Reputational,
		Recurring: rec.Recurring, Cause: rec.Cause, PostmortemAt: rec.PostmortemAt, PostmortemBy: rec.PostmortemBy,
		Classification: map[string]SchemeResult{}}
	if len(rec.Classification) > 0 {
		if err := json.Unmarshal(rec.Classification, &r.Classification); err != nil {
			return nil, err
		}
	}
	if len(rec.Postmortem) > 0 && string(rec.Postmortem) != "null" {
		r.Postmortem = &Postmortem{}
		if err := json.Unmarshal(rec.Postmortem, r.Postmortem); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func loadIncident(ctx context.Context, tx pgx.Tx, id string, lock bool) (*incidentRow, error) {
	q := incidentsql.New(tx)
	var rec incidentsql.GetIncidentRow
	var err error
	if lock {
		var locked incidentsql.LockIncidentRow
		locked, err = q.LockIncident(ctx, id)
		rec = incidentsql.GetIncidentRow(locked)
	} else {
		rec, err = q.GetIncident(ctx, id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return incidentRecord(rec).row()
}

// notificationRecord è la riga letta di una notifica normativa.
type notificationRecord incidentsql.GetNotificationRow

func (rec notificationRecord) notification(now time.Time) (Notification, error) {
	n := Notification{ID: rec.ID, IncidentID: rec.IncidentID, IncidentKey: rec.IncidentKey, Incident: rec.Incident, SchemeKey: rec.SchemeKey,
		SchemeName: rec.SchemeName, StageKey: rec.StageKey, StageName: rec.StageName, Ordinal: rec.Ordinal, Status: rec.Status,
		DueAt: rec.DueAt, Content: rec.Content, Hint: rec.Hint, Reference: rec.Reference, Channel: rec.Channel, Note: rec.Note,
		SubmittedAt: rec.SubmittedAt, SubmittedBy: rec.SubmittedBy}
	if len(rec.DueRule) > 0 {
		n.rule = &Stage{}
		if err := json.Unmarshal(rec.DueRule, n.rule); err != nil {
			return n, err
		}
	}
	if n.DueAt != nil && (n.Status == "pending" || n.Status == "draft") {
		sec := int64(n.DueAt.Sub(now).Seconds())
		n.Seconds = &sec
	}
	return n, nil
}

// notificationRows sono le righe delle query che leggono le notifiche.
type notificationRows interface {
	incidentsql.GetNotificationRow | incidentsql.LockNotificationRow | incidentsql.OpenNotificationsRow |
		incidentsql.NotificationsOfIncidentRow | incidentsql.DueNotificationsRow
}

// notificationsFrom converte le righe lette in notifiche; l'elenco vuoto resta un elenco, non nil.
func notificationsFrom[R notificationRows](rows []R, now time.Time) ([]Notification, error) {
	out := make([]Notification, 0, len(rows))
	for _, r := range rows {
		n, err := notificationRecord(r).notification(now)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// optionalMember è l'id di chi agisce, nullo se manca (sistema).
func optionalMember(id string) *string {
	if strings.TrimSpace(id) == "" {
		return nil
	}
	return &id
}

// Dati dei registri di audit, delle attività e degli avvisi dell'incidente.

type incidentCreatedAudit struct {
	DetectedAt string `json:"detected_at"`
}

type kindAudit struct {
	Kind string `json:"kind"`
}

type classifyAudit struct {
	Major         bool `json:"major"`
	Notifications int  `json:"notifications"`
}

type taskAudit struct {
	Task string `json:"task"`
}

// notificationAudit identifica la notifica normativa nel registro.
type notificationAudit struct {
	Incident string `json:"incident"`
	Stage    string `json:"stage"`
}

type submitAudit struct {
	notificationAudit
	Late bool `json:"late"`
}

type voluntaryAudit struct {
	Incident string `json:"incident"`
	Kind     string `json:"kind"`
}

type draftVersionAudit struct {
	notificationAudit
	Version int    `json:"version"`
	Source  string `json:"source"`
}

type reopenAudit struct {
	notificationAudit
	Reason             string `json:"reason"`
	WasNotRequiredNote string `json:"was_not_required_note"`
}

// submissionSnapshot è l'invio com'era prima e com'è dopo una correzione.
type submissionSnapshot struct {
	SubmittedAt *time.Time `json:"submitted_at"`
	Reference   *string    `json:"reference"`
	Channel     *string    `json:"channel"`
}

type correctAudit struct {
	notificationAudit
	Reason string             `json:"reason"`
	Before submissionSnapshot `json:"before"`
	After  submissionSnapshot `json:"after"`
}

// notificationStage è il payload della storia dell'incidente per una notifica.
type notificationStage struct {
	Scheme string `json:"scheme"`
	Stage  string `json:"stage"`
}

type draftVersionActivity struct {
	notificationStage
	Version int    `json:"version"`
	Source  string `json:"source"`
}

type classifiedActivity struct {
	Major   bool   `json:"major"`
	Summary string `json:"summary"`
}

type classifiedNotice struct {
	Event   string `json:"event"`
	Scheme  string `json:"scheme"`
	Outcome string `json:"outcome"`
}

type dueNotice struct {
	Event  string `json:"event"`
	Scheme string `json:"scheme"`
	Stage  string `json:"stage"`
	Due    string `json:"due"`
}

// auditedPayload è audited con un payload tipizzato.
func auditedPayload(ctx context.Context, tx pgx.Tx, actor engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// noticePayload è il payload di una notifica normativa: suggerimento, riferimento di legge e, per le
// notifiche volontarie, il segno che non sono dovute per obbligo.
type noticePayload struct {
	Hint      string `json:"hint"`
	Reference string `json:"reference"`
	Voluntary bool   `json:"voluntary,omitempty"`
}

// IncidentOptions sono i valori ammessi dei campi a scelta, con il nome da mostrare.
type IncidentOptions struct {
	Cause    map[string]string `json:"cause"`
	DataLoss map[string]string `json:"data_loss"`
}

// IncidentCan dice che cosa può fare chi guarda l'incidente.
type IncidentCan struct {
	Manage bool `json:"manage"`
}

// tenantProfile dà il nome e la valuta di base dell'organizzazione, per le bozze delle notifiche.
func tenantProfile(ctx context.Context, tx pgx.Tx) (name, currency string, err error) {
	p, err := incidentsql.New(tx).TenantProfile(ctx)
	return p.Name, p.BaseCurrency, err
}

// leadEmailOf è l'email del responsabile dell'incidente; vuota se non c'è o non ne ha una.
func leadEmailOf(ctx context.Context, tx pgx.Tx, leadID *string) (string, error) {
	if leadID == nil {
		return "", nil
	}
	email, err := incidentsql.New(tx).MemberEmail(ctx, *leadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return email, err
}

// insertVoluntary crea la notifica volontaria dell'incidente, senza scadenza.
func insertVoluntary(ctx context.Context, tx pgx.Tx, id, incidentID, schemeKey, schemeName string, p noticePayload) error {
	payload, err := json.Marshal(p)
	if err != nil {
		return err
	}
	stage := VoluntaryStage
	return incidentsql.New(tx).InsertVoluntaryNotification(ctx, incidentsql.InsertVoluntaryNotificationParams{ID: id, IncidentID: incidentID,
		SchemeKey: &schemeKey, SchemeName: &schemeName, StageKey: &stage, Payload: payload})
}
