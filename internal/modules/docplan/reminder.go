package docplan

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/docplan/internal/docplansql"
	"regia/internal/modules/projects"
	"regia/internal/platform/audit"
)

// Il sollecito all'autore di un documento del piano: chi pianifica il progetto avvisa
// l'autore che il documento aspetta. Un secondo sollecito entro un giorno non avvisa di nuovo.
const (
	docNudgeEvent = "doc_nudge"
	docNudgeSecs  = 24 * 3600
)

// nudgeNotice è il contenuto dell'avviso di sollecito.
type nudgeNotice struct {
	Event        string `json:"event"`
	Document     string `json:"document"`
	Project      string `json:"project"`
	ProjectTitle string `json:"project_title"`
}

// Remind avvisa l'autore (la persona o i membri del gruppo) del documento richiesto ancora da scrivere o da completare.
// Risponde con la scheda aggiornata; già: l'autore è stato sollecitato nelle ultime 24 ore.
func (s *Service) Remind(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*View, bool, int, error) {
	del, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, false, 0, err
	}
	if del.TypeKey != projects.TypeDeliverable {
		return nil, false, 0, engine.ErrNotFound
	}
	q := docplansql.New(tx)
	d, err := q.DeliverableForRemind(ctx, del.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, 0, engine.ErrNotFound
	}
	if err != nil {
		return nil, false, 0, err
	}
	projectID, status, pageID, authorMember, authorGroup := d.ProjectID, d.Status, d.KbPageID, d.AuthorMemberID, d.AuthorGroupID
	planner, err := s.canPlan(ctx, tx, actor, projectID)
	if err != nil {
		return nil, false, 0, err
	}
	if !planner {
		return nil, false, 0, engine.ErrForbidden
	}
	if status != "pending" && status != "delivered" {
		return nil, false, 0, engine.InvalidCode("validation.docplan.remind_status", "ref", "si sollecita solo un documento ancora da scrivere o da completare")
	}
	if pageID == nil || (authorMember == nil && authorGroup == nil) {
		return nil, false, 0, engine.InvalidCode("validation.docplan.remind_no_author", "ref", "il documento non ha un autore da sollecitare: indicalo nelle persone del progetto")
	}
	already, err := q.RecentlyReminded(ctx, docplansql.RecentlyRemindedParams{ElementID: del.ID, Secs: docNudgeSecs})
	if err != nil {
		return nil, false, 0, err
	}
	proj, err := s.eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return nil, false, 0, err
	}
	sent := 0
	if !already {
		n := notify.Notice{Kind: notify.KindReferent, ElementID: projectID, ActorID: actor.MemberID}
		if authorMember != nil {
			n.Members = []string{*authorMember}
		}
		if authorGroup != nil {
			n.Groups = []string{*authorGroup}
		}
		got, err := notify.EmitPayload(ctx, tx, n, nudgeNotice{Event: docNudgeEvent, Document: del.Title, Project: proj.Key, ProjectTitle: proj.Title})
		if err != nil {
			return nil, false, 0, err
		}
		sent = len(got)
		if err := q.MarkReminded(ctx, del.ID); err != nil {
			return nil, false, 0, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "docplan.remind", EntityType: projects.TypeDeliverable, EntityID: del.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
			return nil, false, 0, err
		}
	}
	v, err := s.view(ctx, tx, actor, proj, nil)
	return v, already, sent, err
}
