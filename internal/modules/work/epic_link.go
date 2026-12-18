package work

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
	var parentID, parentKey, parentType *string
	err := tx.QueryRow(ctx, `select p.id::text, p.ref, t.key from elements e
		left join elements p on p.tenant_id = e.tenant_id and p.id = e.parent_id and p.deleted_at is null
		left join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
		where e.id = $1`, epicID).Scan(&parentID, &parentKey, &parentType)
	if err != nil {
		return o, err
	}
	if parentID == nil {
		return o, nil
	}
	switch *parentType {
	case WorkPackageType:
		o.wpID, o.wpKey = *parentID, *parentKey
	case ImpactType:
		// Il work package nato da questo impatto, se c'è.
		err := tx.QueryRow(ctx, `select e.id::text, e.ref from ext_work_package x
			join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
			where x.impact_id = $1 order by e.number limit 1`, *parentID).Scan(&o.wpID, &o.wpKey)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return o, err
		}
		if errors.Is(err, pgx.ErrNoRows) {
			o.parentKey, o.parentType = *parentKey, *parentType
		}
	default:
		o.parentKey, o.parentType = *parentKey, *parentType
	}
	return o, nil
}

// LinkEpic collega un'epic esistente al work package agile (permesso già controllato).
func (s *Service) LinkEpic(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpRef, epicRef string) (*engine.Element, error) {
	wp, err := s.eng.Get(ctx, tx, actor, wpRef)
	if err != nil {
		return nil, err
	}
	if wp.TypeKey != WorkPackageType {
		return nil, engine.ErrNotFound
	}
	ep, err := s.eng.Get(ctx, tx, actor, epicRef)
	if err != nil {
		return nil, err
	}
	if ep.TypeKey != TypeEpic {
		return nil, engine.NotFound("epic", "epic", "%s non è un'epic", ep.Key)
	}
	var mode string
	var confidential bool
	if err := tx.QueryRow(ctx, `select x.delivery_mode, (w.confidential_root_id is not null or e.confidential_root_id is not null)
		from ext_work_package x join elements w on w.id = x.element_id, elements e where x.element_id = $1 and e.id = $2`, wp.ID, ep.ID).Scan(&mode, &confidential); err != nil {
		return nil, err
	}
	if mode != "agile" {
		return nil, engine.InvalidCode("validation.work.epic_agile_only", "delivery_mode", "l'epic serve solo ai work package agili")
	}
	if confidential {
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
	if _, err := tx.Exec(ctx, "update elements set parent_id = $2, version = version + 1, updated_by = $3 where id = $1", ep.ID, wp.ID, sqlval.Nullable(actor.MemberID)); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, wp.ID, actor.MemberID, "work", "epic", map[string]any{"epic": ep.Key}, nil); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, ep.ID, actor.MemberID, "work", "parent", map[string]any{"key": wp.Key, "title": wp.Title}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "plan.epic.link", EntityType: TypeEpic, EntityID: ep.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"work_package": wp.Key}}); err != nil {
		return nil, err
	}
	return ep, nil
}

// UnlinkEpic stacca l'epic dal work package (permesso già controllato). L'epic resta sulla board del team.
func (s *Service) UnlinkEpic(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpRef, epicRef string) error {
	wp, err := s.eng.Get(ctx, tx, actor, wpRef)
	if err != nil {
		return err
	}
	if wp.TypeKey != WorkPackageType {
		return engine.ErrNotFound
	}
	ep, err := s.eng.Get(ctx, tx, actor, epicRef)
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
	if _, err := tx.Exec(ctx, "update elements set parent_id = null, version = version + 1, updated_by = $2 where id = $1", ep.ID, sqlval.Nullable(actor.MemberID)); err != nil {
		return err
	}
	// L'assegnazione al team che puntava a questa epic non vale più: una nuova epic si potrà creare.
	if _, err := tx.Exec(ctx, `update assignments set status = 'cancelled', delivery_element_id = null
		where element_id = $1 and delivery_element_id = $2 and status not in ('rejected', 'cancelled')`, wp.ID, ep.ID); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, wp.ID, actor.MemberID, "work", "epic_removed", map[string]any{"epic": ep.Key}, nil); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, ep.ID, actor.MemberID, "work", "parent", nil, map[string]any{"key": wp.Key, "title": wp.Title}); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "plan.epic.unlink", EntityType: TypeEpic, EntityID: ep.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"work_package": wp.Key}})
}
