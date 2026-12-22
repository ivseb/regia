package notices

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/platform/sqlval"
)

// DraftVersionInput salva una bozza come versione nuova.
type DraftVersionInput struct {
	Content string                  `json:"content"`
	Fields  []incidents.NoticeField `json:"fields"`
	Source  string                  `json:"source"`
}

// SaveDraftVersion salva il contenuto come bozza (come SaveDraft) e ne registra una versione con i
// campi del modello (incident.manage).
func (s *Service) SaveDraftVersion(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in DraftVersionInput) (*incidents.Notification, *incidents.DraftVersion, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, nil, err
	}
	if in.Source != incidents.DraftByAssistant && in.Source != incidents.DraftByPerson {
		return nil, nil, engine.InvalidValue("source", "origine non ammessa (assistente, persona)")
	}
	if len(in.Fields) > 200 {
		return nil, nil, engine.InvalidCode("validation.risk.text_too_long", "fields", "troppi campi")
	}
	for i := range in.Fields {
		f := &in.Fields[i]
		f.Value = strings.TrimSpace(f.Value)
		if len(f.Value) > 10000 || len(f.Name) > 300 || len(f.Num) > 10 || len(f.Hint) > 1000 || len(f.Source) > 300 {
			return nil, nil, engine.InvalidCode("validation.risk.text_too_long", "fields", "campo troppo lungo")
		}
		if f.Status != "compilato" && f.Status != "da_verificare" && f.Status != "mancante" {
			return nil, nil, engine.InvalidValue("fields", "stato del campo non ammesso (compilato, da_verificare, mancante)")
		}
		if f.Value == "" {
			f.Status = "mancante"
		}
	}
	content := in.Content
	n, err := s.SaveDraftNow(ctx, tx, actor, id, incidents.NotificationInput{Content: &content})
	if err != nil {
		return nil, nil, err
	}
	v, err := s.AddDraftVersion(ctx, tx, actor, n, in.Fields, in.Source)
	if err != nil {
		return nil, nil, err
	}
	return n, v, nil
}

// AddDraftVersion scrive la versione successiva e la segna nella storia dell'incidente.
func (s *Service) AddDraftVersion(ctx context.Context, tx pgx.Tx, actor engine.Actor, n *incidents.Notification, fields []incidents.NoticeField, source string) (*incidents.DraftVersion, error) {
	if fields == nil {
		fields = []incidents.NoticeField{}
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	version, err := incidentsql.New(tx).InsertDraftVersion(ctx, incidentsql.InsertDraftVersionParams{NotificationID: n.ID, Content: n.Content,
		Fields: raw, Source: source, CreatedBy: incidents.OptionalMember(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, n.IncidentID, actor.MemberID, "notification", "draft_version",
		incidents.DraftVersionActivity{NotificationStage: incidents.NotificationStage{Scheme: n.SchemeName, Stage: n.StageName}, Version: version, Source: source}, nil); err != nil {
		return nil, err
	}
	if err := incidents.AuditedPayload(ctx, tx, actor, "regulatory_notification.draft_version", "regulatory_notification", n.ID,
		incidents.DraftVersionAudit{NotificationAudit: incidents.NotificationAudit{Incident: n.IncidentID, Stage: n.StageKey}, Version: version, Source: source}); err != nil {
		return nil, err
	}
	vs, err := s.versions(ctx, tx, n.ID, version)
	if err != nil || len(vs) == 0 {
		return nil, err
	}
	return &vs[0], nil
}

func (s *Service) versions(ctx context.Context, tx pgx.Tx, notificationID string, only int) ([]incidents.DraftVersion, error) {
	versionOnly, err := sqlval.Int32(only)
	if err != nil {
		return nil, err
	}
	rows, err := incidentsql.New(tx).DraftVersions(ctx, incidentsql.DraftVersionsParams{NotificationID: notificationID, VersionOnly: versionOnly})
	if err != nil {
		return nil, err
	}
	out := make([]incidents.DraftVersion, 0, len(rows))
	for _, r := range rows {
		v := incidents.DraftVersion{Version: r.Version, Content: r.Content, Source: r.Source, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, Fields: []incidents.NoticeField{}}
		if len(r.Fields) > 0 {
			if err := json.Unmarshal(r.Fields, &v.Fields); err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// DraftVersions elenca le versioni della bozza di una notifica, dalla più recente (incident.manage).
func (s *Service) DraftVersions(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*incidents.Notification, []incidents.DraftVersion, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, nil, err
	}
	n, err := s.Notification(ctx, tx, id, false)
	if err != nil {
		return nil, nil, err
	}
	vs, err := s.versions(ctx, tx, n.ID, 0)
	return n, vs, err
}

// DraftVersionOf restituisce una versione (0 = l'ultima) per l'esportazione (incident.manage).
func (s *Service) DraftVersionOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, version int) (*incidents.Notification, *incidents.DraftVersion, error) {
	n, vs, err := s.DraftVersions(ctx, tx, actor, id)
	if err != nil {
		return nil, nil, err
	}
	for i := range vs {
		if version == 0 || vs[i].Version == version {
			return n, &vs[i], nil
		}
	}
	return nil, nil, engine.ErrNotFound
}

// NotificationOf restituisce una notifica con i permessi di chi gestisce gli incidenti.
func (s *Service) NotificationOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*incidents.Notification, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	n, err := s.Notification(ctx, tx, id, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	return n, err
}
