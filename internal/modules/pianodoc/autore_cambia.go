package pianodoc

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects"
	"regia/internal/platform/audit"
)

// ChangeAuthor cambia l'autore di un documento del piano: una persona o un gruppo (chi pianifica il progetto),
// finché il documento non è approvato né annullato. L'autore scelto a mano non lo tocca più il ricalcolo
// (fillRoles riempie solo un autore che manca). Restano la storia del progetto e il registro.
func (s *Service) ChangeAuthor(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, memberID, groupID string) (*View, error) {
	memberID, groupID = strings.TrimSpace(memberID), strings.TrimSpace(groupID)
	if (memberID == "") == (groupID == "") {
		return nil, engine.InvalidCode("validation.pianodoc.author_one", "author", "scegli una persona oppure un gruppo")
	}
	del, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if del.TypeKey != projects.TypeDeliverable {
		return nil, engine.ErrNotFound
	}
	var projectID, status string
	var pageID *string
	err = tx.QueryRow(ctx, `select d.project_id::text, d.status, d.kb_page_id::text from ext_deliverable d where d.element_id = $1 and d.internal`, del.ID).
		Scan(&projectID, &status, &pageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	planner, err := s.canPlan(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !planner {
		return nil, engine.ErrForbidden
	}
	if status != "pending" && status != "delivered" {
		return nil, engine.InvalidCode("validation.pianodoc.author_status", "ref", "l'autore si cambia finché il documento non è approvato")
	}
	var name string
	if memberID != "" {
		if !engine.IsUUID(memberID) {
			return nil, engine.InvalidCode("validation.member_not_found", "member_id", "persona inesistente")
		}
		var st string
		err := tx.QueryRow(ctx, "select display_name, status from members where id = $1", memberID).Scan(&name, &st)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.member_not_found", "member_id", "persona inesistente")
		}
		if err != nil {
			return nil, err
		}
		if st != "active" {
			return nil, engine.InvalidCode("validation.pianodoc.author_inactive", "member_id", "questa persona non è attiva: scegline un'altra")
		}
	} else {
		if !engine.IsUUID(groupID) {
			return nil, engine.InvalidCode("validation.pianodoc.author_group", "group_id", "gruppo inesistente")
		}
		err := tx.QueryRow(ctx, "select name from groups where id = $1", groupID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidCode("validation.pianodoc.author_group", "group_id", "gruppo inesistente")
		}
		if err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `update ext_deliverable set author_member_id = nullif($2, '')::uuid, author_group_id = nullif($3, '')::uuid where element_id = $1`,
		del.ID, memberID, groupID); err != nil {
		return nil, err
	}
	// La pagina da scrivere ha lo stesso responsabile: la persona scelta, o nessuno se l'autore è un gruppo.
	if pageID != nil {
		if _, err := tx.Exec(ctx, `update elements set assignee_id = nullif($2, '')::uuid where id = $1`, *pageID, memberID); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "pianodoc", "author", map[string]any{"document": del.Title, "author": name}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "pianodoc.author", EntityType: projects.TypeDeliverable, EntityID: del.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"member_id": memberID, "group_id": groupID}}); err != nil {
		return nil, err
	}
	proj, err := s.eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, proj, nil)
}
