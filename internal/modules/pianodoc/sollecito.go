package pianodoc

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects"
	"regia/internal/platform/audit"
)

// Il sollecito all'autore di un documento del piano (verifica di usabilità, L5): chi pianifica il progetto avvisa
// l'autore che il documento aspetta. Un secondo sollecito entro un giorno non avvisa di nuovo.
const (
	docNudgeEvent = "doc_nudge"
	docNudgeSecs  = 24 * 3600
)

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
	var projectID, status string
	var pageID, authorMember, authorGroup *string
	err = tx.QueryRow(ctx, `select d.project_id::text, d.status, d.kb_page_id::text, d.author_member_id::text, d.author_group_id::text
		from ext_deliverable d where d.element_id = $1 and d.internal`, del.ID).Scan(&projectID, &status, &pageID, &authorMember, &authorGroup)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, 0, engine.ErrNotFound
	}
	if err != nil {
		return nil, false, 0, err
	}
	planner, err := s.canPlan(ctx, tx, actor, projectID)
	if err != nil {
		return nil, false, 0, err
	}
	if !planner {
		return nil, false, 0, engine.ErrForbidden
	}
	if status != "pending" && status != "delivered" {
		return nil, false, 0, engine.InvalidCode("validation.pianodoc.remind_status", "ref", "si sollecita solo un documento ancora da scrivere o da completare")
	}
	if pageID == nil || (authorMember == nil && authorGroup == nil) {
		return nil, false, 0, engine.InvalidCode("validation.pianodoc.remind_no_author", "ref", "il documento non ha un autore da sollecitare: indicalo nelle persone del progetto")
	}
	var already bool
	if err := tx.QueryRow(ctx, `select coalesce(reminded_at > now() - make_interval(secs => $2), false) from ext_deliverable where element_id = $1`,
		del.ID, docNudgeSecs).Scan(&already); err != nil {
		return nil, false, 0, err
	}
	proj, err := s.eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return nil, false, 0, err
	}
	sent := 0
	if !already {
		n := notify.Notice{Kind: notify.KindReferent, ElementID: projectID, ActorID: actor.MemberID,
			Payload: map[string]any{"event": docNudgeEvent, "document": del.Title, "project": proj.Key, "project_title": proj.Title}}
		if authorMember != nil {
			n.Members = []string{*authorMember}
		}
		if authorGroup != nil {
			n.Groups = []string{*authorGroup}
		}
		got, err := notify.Emit(ctx, tx, n)
		if err != nil {
			return nil, false, 0, err
		}
		sent = len(got)
		if _, err := tx.Exec(ctx, `update ext_deliverable set reminded_at = now() where element_id = $1`, del.ID); err != nil {
			return nil, false, 0, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "pianodoc.remind", EntityType: projects.TypeDeliverable, EntityID: del.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
			return nil, false, 0, err
		}
	}
	v, err := s.view(ctx, tx, actor, proj, nil)
	return v, already, sent, err
}
