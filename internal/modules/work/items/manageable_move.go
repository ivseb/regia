package items

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// MoveToSpace sposta l'elemento (con i figli) nello spazio di un altro team.
//
// Ogni elemento spostato prende il numero successivo dello spazio di arrivo (spaces.next_number, con il lock di riga):
// la numerazione resta senza buchi e senza ripetizioni, la chiave cambia (WEB-12 → INT-40) e il database tiene la vecchia
// come alias (element_key_aliases, trigger elements_assign_ref), che continua ad aprire l'elemento. L'epica o la story
// dello spazio di partenza e lo sprint si tolgono; la posizione va in fondo all'ordine del nuovo spazio. Il processo
// si riallinea (RealignProcess): la fase si porta per nome, poi per categoria.
func (s *Service) MoveToSpace(ctx context.Context, tx pgx.Tx, who engine.Actor, ref, spaceKey string) (*engine.Element, error) {
	el, actor, sp, ids, err := s.moveToSpaceChecks(ctx, tx, who, ref, spaceKey)
	if err != nil {
		return nil, err
	}
	before, err := s.moveLoadBefore(ctx, tx, actor, ids)
	if err != nil {
		return nil, err
	}
	if err := audit.LockChain(ctx, tx); err != nil {
		return nil, err
	}
	q := boardsql.New(tx)
	if err := s.moveDetach(ctx, tx, q, actor, el, before); err != nil {
		return nil, err
	}
	oldKeys, err := moveRenumber(ctx, q, actor, sp.ID, before)
	if err != nil {
		return nil, err
	}
	if err := core.FillRanksIn(ctx, tx, sp.ID); err != nil {
		return nil, err
	}
	for _, b := range before {
		after, err := s.Eng.Get(ctx, tx, actor, b.ID)
		if err != nil {
			return nil, err
		}
		if _, err := s.Eng.RealignProcess(ctx, tx, actor, b, after); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, b.ID, actor.MemberID, "work", "space",
			core.SpaceKeyDTO{Space: sp.Key, Key: after.Key}, core.SpaceKeyDTO{Space: b.SpaceKey, Key: oldKeys[b.ID]}); err != nil {
			return nil, err
		}
	}
	fresh, err := s.Eng.Get(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.move_space", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.MoveSpaceAuditDTO{FromKey: el.Key, ToKey: fresh.Key, From: el.SpaceKey, To: sp.Key, Moved: len(ids)}); err != nil {
		return nil, err
	}
	return fresh, nil
}

// moveToSpaceChecks fa i controlli di MoveToSpace (permessi, spazio di arrivo, tipi ammessi) e restituisce l'elemento con i suoi discendenti.
func (s *Service) moveToSpaceChecks(ctx context.Context, tx pgx.Tx, who engine.Actor, ref, spaceKey string) (*engine.Element, engine.Actor, *core.SpaceRow, []string, error) {
	el, actor, err := s.WorkItem(ctx, tx, who, ref, core.AnyWork)
	if err != nil {
		return nil, engine.Actor{}, nil, nil, err
	}
	if err := s.Eng.CheckEditableByID(ctx, tx, actor, el.ID); err != nil {
		return nil, engine.Actor{}, nil, nil, err
	}
	sp, err := core.LoadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, engine.Actor{}, nil, nil, engine.NotFound("space", "space", "spazio inesistente")
	}
	if sp.ID == el.SpaceID {
		return nil, engine.Actor{}, nil, nil, engine.InvalidParams("validation.work.move_same_space", "space", map[string]any{"space": sp.Key}, "%s è già nello spazio %s", el.Key, sp.Key)
	}
	if sp.TeamID == nil {
		return nil, engine.Actor{}, nil, nil, engine.InvalidCode("validation.work.move_not_team_space", "space", "lo spazio di arrivo non è quello di un team")
	}
	// Scrivere nello spazio di arrivo: lo chiede alla persona vera (who), non all'attore di lavoro.
	if ok, err := core.CanWork(ctx, tx, who, sp.ID); err != nil {
		return nil, engine.Actor{}, nil, nil, err
	} else if !ok {
		return nil, engine.Actor{}, nil, nil, engine.ErrForbidden
	}
	ids, err := descendants(ctx, tx, el.ID)
	if err != nil {
		return nil, engine.Actor{}, nil, nil, err
	}
	if missing, err := typesMissingIn(ctx, tx, sp.ID, ids); err != nil {
		return nil, engine.Actor{}, nil, nil, err
	} else if len(missing) > 0 {
		return nil, engine.Actor{}, nil, nil, engine.InvalidParams("validation.work.move_type_not_admitted", "space", map[string]any{"space": sp.Key, "types": strings.Join(missing, ", ")},
			"lo spazio %s non ammette: %s", sp.Key, strings.Join(missing, ", "))
	}
	return el, actor, sp, ids, nil
}

// moveLoadBefore legge gli elementi com'erano, per riallineare il processo e per la storia.
func (s *Service) moveLoadBefore(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]*engine.Element, error) {
	before := make([]*engine.Element, 0, len(ids))
	for _, id := range ids {
		b, err := s.Eng.Get(ctx, tx, actor, id)
		if err != nil {
			return nil, err
		}
		before = append(before, b)
	}
	return before, nil
}

// moveDetach stacca l'elemento dall'epica o dalla story di prima e tutti dagli sprint.
func (s *Service) moveDetach(ctx context.Context, tx pgx.Tx, q *boardsql.Queries, actor engine.Actor, el *engine.Element, before []*engine.Element) error {
	if el.ParentID != nil {
		if err := q.DetachParent(ctx, el.ID); err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "parent", nil, elementRef(ctx, tx, *el.ParentID)); err != nil {
			return err
		}
	}
	plannedID, err := core.RelationTypeID(ctx, tx, core.RelPlannedIn)
	if err != nil {
		return err
	}
	for _, b := range before {
		if cur, err := currentSprint(ctx, tx, b.ID); err != nil {
			return err
		} else if cur != "" {
			if err := q.ClearPlannedIn(ctx, boardsql.ClearPlannedInParams{SourceID: b.ID, TypeID: plannedID}); err != nil {
				return err
			}
			if err := engine.AddActivity(ctx, tx, b.ID, actor.MemberID, "work", "sprint", nil, elementRef(ctx, tx, cur)); err != nil {
				return err
			}
		}
	}
	return nil
}

// moveRenumber assegna i numeri nuovi dello spazio di arrivo, nello stesso ordine di prima, e restituisce le vecchie chiavi.
func moveRenumber(ctx context.Context, q *boardsql.Queries, actor engine.Actor, spaceID string, before []*engine.Element) (map[string]string, error) {
	// Numeri nuovi, nello stesso ordine di prima. I tipi con prefisso proprio restano nella loro fascia riservata.
	var plain, aux int64
	for _, b := range before {
		prefixed, err := q.TypeHasPrefix(ctx, b.TypeID)
		if err != nil {
			return nil, err
		}
		if prefixed {
			aux++
		} else {
			plain++
		}
	}
	next, err := q.ReserveNumbers(ctx, boardsql.ReserveNumbersParams{ID: spaceID, Plain: plain, Aux: aux})
	if err != nil {
		return nil, err
	}
	nextPlain, nextAux := next.NextPlain, next.NextAux
	oldKeys := map[string]string{}
	for _, b := range before {
		prefixed, err := q.TypeHasPrefix(ctx, b.TypeID)
		if err != nil {
			return nil, err
		}
		n := nextPlain
		if prefixed {
			n = engine.AuxNumberBase + nextAux
			nextAux++
		} else {
			nextPlain++
		}
		if err := q.MoveElementToSpace(ctx, boardsql.MoveElementToSpaceParams{ID: b.ID, SpaceID: spaceID, Number: n, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return nil, err
		}
		oldKeys[b.ID] = b.Key
	}
	return oldKeys, nil
}
