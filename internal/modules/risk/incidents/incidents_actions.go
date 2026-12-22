package incidents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/incidentsql"
	"regia/internal/modules/risk/providers"
	"regia/internal/platform/rbac"
)

// ---------------------------------------------------------------------------
// Postmortem e azioni correttive

// SavePostmortem salva il postmortem (incident.manage).
func (s *Service) SavePostmortem(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, pm Postmortem) (*IncidentView, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.IncidentType)
	if err != nil {
		return nil, err
	}
	pm.Summary, pm.RootCause, pm.Lessons = strings.TrimSpace(pm.Summary), strings.TrimSpace(pm.RootCause), strings.TrimSpace(pm.Lessons)
	if pm.Summary == "" {
		return nil, engine.Required("summary", "il riepilogo del postmortem è obbligatorio")
	}
	if len(pm.Summary)+len(pm.RootCause)+len(pm.Lessons) > 50000 {
		return nil, engine.InvalidCode("validation.risk.text_too_long", "summary", "postmortem troppo lungo")
	}
	raw, _ := json.Marshal(pm)
	if err := incidentsql.New(tx).SavePostmortem(ctx, incidentsql.SavePostmortemParams{ID: el.ID, Postmortem: raw, By: OptionalMember(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "incident", "postmortem", struct {
		Saved bool `json:"saved"`
	}{true}, nil); err != nil {
		return nil, err
	}
	if err := core.Audited(ctx, tx, actor, "incident.postmortem", core.IncidentType, el.ID, nil); err != nil {
		return nil, err
	}
	return s.IncidentView(ctx, tx, actor, el.ID)
}

// ActionInput crea un'azione correttiva.
type ActionInput struct {
	Title      string `json:"title"`
	Body       string `json:"body_text"`
	AssigneeID string `json:"assignee_id"`
	TeamID     string `json:"team_id"` // vuoto = nello spazio degli incidenti
	Due        string `json:"due"`
}

// AddAction crea un task collegato all'incidente (incident.manage): nello spazio del team
// indicato (così compare nella sua board) oppure nello spazio degli incidenti.
func (s *Service) AddAction(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ActionInput) (*IncidentView, error) {
	if err := core.RequireIncident(actor); err != nil {
		return nil, err
	}
	el, err := s.ResolveTyped(ctx, tx, actor, ref, core.IncidentType)
	if err != nil {
		return nil, err
	}
	if ok, err := core.TypeExists(ctx, tx, core.TaskType); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.Required("type", "le azioni correttive sono task: serve il work management")
	}
	space := core.IncidentSpace
	if strings.TrimSpace(in.TeamID) != "" {
		sp, err := incidentsql.New(tx).TeamSpace(ctx, strings.TrimSpace(in.TeamID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
		}
		if err != nil {
			return nil, err
		}
		if sp == "" {
			return nil, engine.InvalidCode("validation.risk.team_no_workspace", "team_id", "il team non ha uno spazio di lavoro")
		}
		space = sp
	}
	due, err := core.ParseDate("due", in.Due)
	if err != nil {
		return nil, err
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		body = "Azione correttiva dell'incidente " + el.Key + "."
	}
	sys := actor
	sys.Permissions = append(slices.Clone(actor.Permissions), rbac.ElementWrite)
	task, err := s.Eng.Create(ctx, tx, sys, engine.CreateInput{SpaceKey: space, TypeKey: core.TaskType, Title: in.Title, BodyText: body, AssigneeID: strings.TrimSpace(in.AssigneeID)})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "assignee_id", "membro inesistente")
		}
		return nil, err
	}
	if due != nil {
		if err := incidentsql.New(tx).SetElementDue(ctx, incidentsql.SetElementDueParams{ID: task.ID, DueAt: due}); err != nil {
			return nil, err
		}
	}
	if _, err := core.Relate(ctx, tx, actor, core.RelCorrective, task.ID, el.ID); err != nil {
		return nil, err
	}
	if err := AddEvent(ctx, tx, actor, el.ID, s.NowUTC(), "action", "Azione correttiva "+task.Key+": "+task.Title, true); err != nil {
		return nil, err
	}
	if err := AuditedPayload(ctx, tx, actor, "incident.action", core.IncidentType, el.ID, taskAudit{Task: task.ID}); err != nil {
		return nil, err
	}
	return s.IncidentView(ctx, tx, actor, el.ID)
}

// ActionRef è un'azione correttiva con assegnatario e scadenza.
type ActionRef struct {
	core.Ref
	Assignee *string `json:"assignee"`
	Due      *string `json:"due"`
}

func correctiveActions(ctx context.Context, tx pgx.Tx, incidentID string) ([]ActionRef, error) {
	rows, err := incidentsql.New(tx).CorrectiveActions(ctx, incidentsql.CorrectiveActionsParams{Corrective: core.RelCorrective, IncidentID: incidentID})
	if err != nil {
		return nil, err
	}
	out := make([]ActionRef, 0, len(rows))
	for _, r := range rows {
		out = append(out, ActionRef{Ref: core.Ref{ID: r.ID, Key: r.Key, Title: r.Title, Type: r.Type, TypeName: r.TypeName, State: r.State,
			StateCat: r.StateCat, Critical: r.Critical}, Assignee: r.Assignee, Due: core.DateStr(r.DueAt)})
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Azione incident_stage

// ActionIncident porta l'incidente allo stadio chiesto dall'azione del processo.
func (s *Service) ActionIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != core.IncidentType {
		return "incident_stage vale solo sugli incidenti", nil
	}
	r, err := loadIncident(ctx, tx, el.ID, true)
	if errors.Is(err, engine.ErrNotFound) {
		return "", engine.ErrNoEffect
	}
	if err != nil {
		return "", err
	}
	switch a.Ref {
	case "detected":
		has, err := incidentsql.New(tx).HasDetectedEvent(ctx, el.ID)
		if err != nil {
			return "", err
		}
		if has {
			return "", engine.ErrNoEffect
		}
		if err := AddEvent(ctx, tx, actor, el.ID, r.DetectedAt, "detected", "Incidente rilevato", true); err != nil {
			return "", err
		}
		return "", engine.ErrNoEffect
	case "classified":
		c, err := s.classify(ctx, tx, actor, el.ID, false)
		if err != nil {
			return "", err
		}
		var pos []string
		for _, res := range c.Results {
			if res.Positive {
				pos = append(pos, res.Name)
			}
		}
		if len(pos) == 0 {
			return "nessuno schema con esito positivo", nil
		}
		return fmt.Sprintf("%s: %d notifiche da preparare", strings.Join(pos, ", "), c.Created), nil
	case "resolved":
		now := s.NowUTC()
		if err := incidentsql.New(tx).MarkResolved(ctx, incidentsql.MarkResolvedParams{ID: el.ID, At: &now}); err != nil {
			return "", err
		}
		if r.ResolvedAt == nil {
			if err := AddEvent(ctx, tx, actor, el.ID, s.NowUTC(), "resolved", "Servizio ripristinato", true); err != nil {
				return "", err
			}
		}
		return "", engine.ErrNoEffect
	case "closed":
		if err := AddEvent(ctx, tx, actor, el.ID, s.NowUTC(), "closed", "Incidente chiuso", true); err != nil {
			return "", err
		}
		return "", engine.ErrNoEffect
	}
	return "stadio " + a.Ref + " non ammesso", nil
}

// NotifyIncident avvisa il responsabile e la gestione incidenti.
func (s *Service) NotifyIncident(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, payload any) error {
	members, groups, err := providers.RoleHolders(ctx, tx, id, core.RoleIncidentLead, core.RoleIncidentTeam)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindRisk, ElementID: id, ActorID: actor.MemberID, Members: members, Groups: groups}, payload)
	return err
}
