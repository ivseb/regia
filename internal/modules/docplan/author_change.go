package docplan

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/docplan/internal/docplansql"
	"regia/internal/modules/projects"
	"regia/internal/platform/audit"
)

// authorActivity e authorAudit sono i dati mostrati sul progetto e registrati al cambio di autore.
type authorActivity struct {
	Document string `json:"document"`
	Author   string `json:"author"`
}

type authorAudit struct {
	MemberID string `json:"member_id"`
	GroupID  string `json:"group_id"`
}

// authorName controlla che la persona (attiva) o il gruppo scelti esistano e ne dà il nome.
func (s *Service) authorName(ctx context.Context, q *docplansql.Queries, memberID, groupID string) (string, error) {
	if memberID != "" {
		if !engine.IsUUID(memberID) {
			return "", engine.InvalidCode("validation.member_not_found", "member_id", "persona inesistente")
		}
		m, err := q.ActiveMember(ctx, memberID)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", engine.InvalidCode("validation.member_not_found", "member_id", "persona inesistente")
		}
		if err != nil {
			return "", err
		}
		if m.Status != "active" {
			return "", engine.InvalidCode("validation.docplan.author_inactive", "member_id", "questa persona non è attiva: scegline un'altra")
		}
		return m.DisplayName, nil
	}
	if !engine.IsUUID(groupID) {
		return "", engine.InvalidCode("validation.docplan.author_group", "group_id", "gruppo inesistente")
	}
	name, err := q.GroupName(ctx, groupID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.InvalidCode("validation.docplan.author_group", "group_id", "gruppo inesistente")
	}
	return name, err
}

// ChangeAuthor cambia l'autore di un documento del piano: una persona o un gruppo (chi pianifica il progetto),
// finché il documento non è approvato né annullato. L'autore scelto a mano non lo tocca più il ricalcolo
// (fillRoles riempie solo un autore che manca). Restano la storia del progetto e il registro.
func (s *Service) ChangeAuthor(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, memberID, groupID string) (*View, error) {
	memberID, groupID = strings.TrimSpace(memberID), strings.TrimSpace(groupID)
	if (memberID == "") == (groupID == "") {
		return nil, engine.InvalidCode("validation.docplan.author_one", "author", "scegli una persona oppure un gruppo")
	}
	del, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if del.TypeKey != projects.TypeDeliverable {
		return nil, engine.ErrNotFound
	}
	q := docplansql.New(tx)
	d, err := q.DeliverableForAuthor(ctx, del.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	projectID, status, pageID := d.ProjectID, d.Status, d.KbPageID
	planner, err := s.canPlan(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !planner {
		return nil, engine.ErrForbidden
	}
	if status != "pending" && status != "delivered" {
		return nil, engine.InvalidCode("validation.docplan.author_status", "ref", "l'autore si cambia finché il documento non è approvato")
	}
	name, err := s.authorName(ctx, q, memberID, groupID)
	if err != nil {
		return nil, err
	}
	if err := q.SetAuthor(ctx, docplansql.SetAuthorParams{ElementID: del.ID, MemberID: memberID, GroupID: groupID}); err != nil {
		return nil, err
	}
	// La pagina da scrivere ha lo stesso responsabile: la persona scelta, o nessuno se l'autore è un gruppo.
	if pageID != nil {
		if err := q.SetPageAssignee(ctx, docplansql.SetPageAssigneeParams{ID: *pageID, MemberID: memberID}); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "docplan", "author", authorActivity{Document: del.Title, Author: name}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "docplan.author", EntityType: projects.TypeDeliverable, EntityID: del.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, authorAudit{MemberID: memberID, GroupID: groupID}); err != nil {
		return nil, err
	}
	proj, err := s.eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return nil, err
	}
	return s.view(ctx, tx, actor, proj, nil)
}
