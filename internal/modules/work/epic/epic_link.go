package epic

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Epic esistente di un work package agile: oltre a crearne una nuova, il piano ne collega una che c'è già nello
// spazio di un team (l'epic diventa figlia del work package) e la stacca. Il permesso (chi pianifica il progetto) lo
// controlla il chiamante, come per LinkRisk; qui valgono le regole del dato:
//   - il work package è agile;
//   - l'epic non è già di un altro work package (né figlia di un impatto, né di altro): chi la ha già la tiene;
//   - le epic nate dall'impatto della richiesta non si staccano: appartengono all'impatto.

// epicOwner dice a chi appartiene l'epic: il work package (chiave) che la ha come figlia o che nasce dal suo impatto;
// altrimenti il genitore che ha (chiave e tipo). Tutti vuoti: l'epic è libera.
type epicOwner struct{ wpID, wpKey, parentKey, parentType string }

func ownerOfEpic(ctx context.Context, tx pgx.Tx, epicID string) (epicOwner, error) {
	var o epicOwner
	q := boardsql.New(tx)
	parent, err := q.EpicParent(ctx, epicID)
	if err != nil {
		return o, err
	}
	if parent.ParentID == nil {
		return o, nil
	}
	parentKey, parentType := sqlval.Deref(parent.ParentRef), sqlval.Deref(parent.ParentType)
	switch parentType {
	case core.WorkPackageType:
		o.wpID, o.wpKey = *parent.ParentID, parentKey
	case core.ImpactType:
		// Il work package nato da questo impatto, se c'è.
		wp, err := q.WorkPackageOfImpact(ctx, *parent.ParentID)
		switch {
		case err == nil:
			o.wpID, o.wpKey = wp.ID, wp.Ref
		case errors.Is(err, pgx.ErrNoRows):
			o.parentKey, o.parentType = parentKey, parentType
		default:
			return o, err
		}
	default:
		o.parentKey, o.parentType = parentKey, parentType
	}
	return o, nil
}

// LinkEpic collega un'epic esistente al work package agile (permesso già controllato).
func (s *Service) LinkEpic(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpRef, epicRef string) (*engine.Element, error) {
	wp, err := s.Eng.Get(ctx, tx, actor, wpRef)
	if err != nil {
		return nil, err
	}
	if wp.TypeKey != core.WorkPackageType {
		return nil, engine.ErrNotFound
	}
	ep, err := s.Eng.Get(ctx, tx, actor, epicRef)
	if err != nil {
		return nil, err
	}
	if ep.TypeKey != core.TypeEpic {
		return nil, engine.NotFound("epic", "epic", "%s non è un'epic", ep.Key)
	}
	facts, err := boardsql.New(tx).EpicLinkFacts(ctx, boardsql.EpicLinkFactsParams{WorkPackageID: wp.ID, EpicID: ep.ID})
	if err != nil {
		return nil, err
	}
	if facts.DeliveryMode != "agile" {
		return nil, engine.InvalidCode("validation.work.epic_agile_only", "delivery_mode", "l'epic serve solo ai work package agili")
	}
	if facts.Confidential {
		return nil, engine.InvalidCode("validation.work.epic_confidential", "epic", "un elemento riservato non si collega: chiedi all'amministratore")
	}
	o, err := ownerOfEpic(ctx, tx, ep.ID)
	if err != nil {
		return nil, err
	}
	switch {
	case o.wpID == wp.ID:
		return nil, engine.InvalidParams("validation.work.epic_already_here", "epic", map[string]any{"epic": ep.Key},
			"l'epic %s è già di questo work package", ep.Key)
	case o.wpID != "":
		return nil, engine.InvalidParams("validation.work.epic_other_wp", "epic", map[string]any{"epic": ep.Key, "work_package": o.wpKey},
			"l'epic %s è già del work package %s: si stacca da lì prima", ep.Key, o.wpKey)
	case o.parentKey != "":
		return nil, engine.InvalidParams("validation.work.epic_has_parent", "epic", map[string]any{"epic": ep.Key, "parent": o.parentKey},
			"l'epic %s dipende già da %s", ep.Key, o.parentKey)
	}
	if err := boardsql.New(tx).SetElementParent(ctx, boardsql.SetElementParentParams{ID: ep.ID, ParentID: &wp.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, wp.ID, actor.MemberID, "work", "epic", core.EpicRefDTO{Epic: ep.Key}, nil); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, ep.ID, actor.MemberID, "work", "parent", core.KeyTitleDTO{Key: wp.Key, Title: wp.Title}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.epic.link", EntityType: core.TypeEpic, EntityID: ep.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.WorkPackageKeyDTO{WorkPackage: wp.Key}); err != nil {
		return nil, err
	}
	return ep, nil
}

// UnlinkEpic stacca l'epic dal work package (permesso già controllato). L'epic resta sulla board del team.
func (s *Service) UnlinkEpic(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpRef, epicRef string) error {
	wp, err := s.Eng.Get(ctx, tx, actor, wpRef)
	if err != nil {
		return err
	}
	if wp.TypeKey != core.WorkPackageType {
		return engine.ErrNotFound
	}
	ep, err := s.Eng.Get(ctx, tx, actor, epicRef)
	if err != nil {
		return err
	}
	if ep.ParentID == nil || *ep.ParentID != wp.ID {
		o, err := ownerOfEpic(ctx, tx, ep.ID)
		if err != nil {
			return err
		}
		if o.wpID == wp.ID {
			return engine.InvalidParams("validation.work.epic_detach_impact", "epic", map[string]any{"epic": ep.Key},
				"l'epic %s nasce dall'impatto della richiesta: non si stacca", ep.Key)
		}
		return engine.NotFound("epic", "epic", "l'epic %s non è di questo work package", ep.Key)
	}
	q := boardsql.New(tx)
	if err := q.SetElementParent(ctx, boardsql.SetElementParentParams{ID: ep.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	// L'assegnazione al team che puntava a questa epic non vale più: una nuova epic si potrà creare.
	if err := q.CancelEpicAssignments(ctx, boardsql.CancelEpicAssignmentsParams{ElementID: wp.ID, EpicID: &ep.ID}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, wp.ID, actor.MemberID, "work", "epic_removed", core.EpicRefDTO{Epic: ep.Key}, nil); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, ep.ID, actor.MemberID, "work", "parent", nil, core.KeyTitleDTO{Key: wp.Key, Title: wp.Title}); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.epic.unlink", EntityType: core.TypeEpic, EntityID: ep.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.WorkPackageKeyDTO{WorkPackage: wp.Key})
}
