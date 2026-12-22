package knowledge

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// MoveInput sposta una pagina nell'albero.
type MoveInput struct {
	// Space: chiave dello spazio di destinazione; assente o uguale a quello di oggi = resta nello spazio. Cambiando
	// spazio il genitore è quello indicato in Parent (vuoto = radice) e le sottopagine vanno con la pagina.
	Space  *string `json:"space"`
	Parent *string `json:"parent"` // nuovo genitore (vuoto = radice); assente = stesso genitore
	After  string  `json:"after"`
	Before string  `json:"before"`
}

// MovePage cambia genitore e posizione tra i fratelli (una riga scritta).
func (s *Service) MovePage(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in MoveInput) (*PageView, error) {
	el, sp, _, err := s.loadPage(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Write {
		return nil, engine.ErrForbidden
	}
	target, cross := sp, false
	if in.Space != nil && strings.TrimSpace(*in.Space) != "" && !strings.EqualFold(strings.TrimSpace(*in.Space), sp.Key) {
		dest, err := s.space(ctx, tx, actor, *in.Space)
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("space", "space", "lo spazio di destinazione non esiste")
		}
		if err != nil {
			return nil, err
		}
		if !dest.Rights.Write {
			return nil, engine.ErrForbidden
		}
		if dest.Archived {
			return nil, engine.InvalidCode("validation.knowledge.move_space_archived", "space", "lo spazio di destinazione è archiviato")
		}
		target, cross = dest, true
	}
	parentID, err := s.moveParent(ctx, tx, actor, el, target, cross, in)
	if err != nil {
		return nil, err
	}
	rank, err := placeAmong(ctx, tx, target.ID, el.ID, parentID, in.After, in.Before)
	if err != nil {
		return nil, err
	}
	if cross {
		moved, err := s.moveToSpace(ctx, tx, actor, el, target, parentID, rank)
		if err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "page", "moved", struct {
			Space string `json:"space"`
			Pages int    `json:"pages"`
		}{target.Key, moved}, struct {
			Space string `json:"space"`
		}{sp.Key}); err != nil {
			return nil, err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.move", EntityType: TypePage, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			ParentID  string `json:"parent_id"`
			SpaceFrom string `json:"space_from"`
			SpaceTo   string `json:"space_to"`
			Pages     int    `json:"pages"`
		}{parentID, sp.Key, target.Key, moved}); err != nil {
			return nil, err
		}
		return s.GetPage(ctx, tx, actor, el.ID)
	}
	if err := knowledgesql.New(tx).SetPageParent(ctx, knowledgesql.SetPageParentParams{ID: el.ID, ParentID: sqlval.OptionalString(parentID), Rank: rank}); err != nil {
		return nil, err
	}
	type parentChange struct {
		ParentID string `json:"parent_id"`
	}
	if parentID != sqlval.Deref(el.ParentID) {
		if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "page", "moved", parentChange{parentID}, parentChange{sqlval.Deref(el.ParentID)}); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.move", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, parentChange{parentID}); err != nil {
		return nil, err
	}
	return s.GetPage(ctx, tx, actor, el.ID)
}

// moveParent decide il genitore della pagina dopo lo spostamento: quello attuale, la radice o la pagina indicata,
// che deve stare nello spazio di destinazione e non può essere la pagina stessa né una sua sottopagina.
func (s *Service) moveParent(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, target *Space, cross bool, in MoveInput) (string, error) {
	parentID := sqlval.Deref(el.ParentID)
	if cross {
		parentID = ""
	}
	if in.Parent == nil {
		return parentID, nil
	}
	if *in.Parent == "" {
		return "", nil
	}
	parent, err := s.eng.Get(ctx, tx, actor, *in.Parent)
	if err != nil || parent.TypeKey != TypePage || parent.SpaceID != target.ID {
		return "", engine.NotFound("parent", "page", "la pagina genitore non esiste nello spazio di destinazione")
	}
	if parent.ID == el.ID {
		return "", engine.InvalidCode("validation.knowledge.page_parent_self", "parent", "una pagina non può stare dentro sé stessa")
	}
	cycle, err := knowledgesql.New(tx).IsDescendantOf(ctx, knowledgesql.IsDescendantOfParams{ParentID: parent.ID, PageID: el.ID})
	if err != nil {
		return "", err
	}
	if cycle {
		return "", engine.InvalidCode("validation.knowledge.page_parent_descendant", "parent", "una pagina non può stare dentro una sua sottopagina")
	}
	return parent.ID, nil
}

// moveToSpace porta la pagina e le sue sottopagine in un altro spazio. La chiave contiene la chiave dello spazio
// (DOC-12 → ARCH-7): ogni pagina riceve il numero successivo dello spazio di destinazione, il database riscrive la chiave
// (elements_assign_ref) e tiene la vecchia come alias, così i collegamenti e i testi che la citano continuano a funzionare.
// Un documento controllato in revisione non si sposta, né una pagina riservata o bloccata da altri. Restituisce quante
// pagine sono state spostate.
func (s *Service) moveToSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, target *Space, parentID, rank string) (int, error) {
	q := knowledgesql.New(tx)
	allowed, err := q.SpaceAcceptsType(ctx, knowledgesql.SpaceAcceptsTypeParams{SpaceID: target.ID, TypeKey: TypePage})
	if err != nil {
		return 0, err
	}
	if !allowed {
		return 0, engine.InvalidCode("validation.knowledge.move_space_type", "space", "lo spazio di destinazione non accetta pagine")
	}
	nodes, err := q.PageSubtree(ctx, el.ID)
	if err != nil {
		return 0, err
	}
	for _, n := range nodes {
		switch {
		case n.Kind != TypePage:
			return 0, engine.InvalidCode("validation.knowledge.move_not_pages", "space", "sotto la pagina c'è qualcosa che non è una pagina: lo spazio non si cambia")
		case n.Controlled && n.Category == "in_progress":
			return 0, engine.InvalidCode("validation.knowledge.move_in_review", "space", "un documento controllato in revisione non si sposta: aspetta l'esito o ritiralo dalla revisione")
		case n.Secret:
			return 0, engine.InvalidCode("validation.knowledge.move_confidential", "space", "una pagina riservata non cambia spazio")
		}
		if l, err := activeLock(ctx, tx, n.ID, actor.MemberID); err != nil {
			return 0, err
		} else if l != nil && !l.Mine {
			return 0, &LockedError{Lock: l}
		}
	}
	// Lo stesso ordine di chi crea un elemento: prima il lock dell'audit, poi la riga dello spazio.
	if err := audit.LockChain(ctx, tx); err != nil {
		return 0, err
	}
	for i, n := range nodes {
		number, err := q.NextSpaceNumber(ctx, target.ID)
		if err != nil {
			return 0, err
		}
		if i == 0 {
			err = q.MoveRootToSpace(ctx, knowledgesql.MoveRootToSpaceParams{ID: n.ID, SpaceID: target.ID, Number: number,
				ParentID: sqlval.OptionalString(parentID), Rank: rank})
		} else {
			err = q.MoveDescendantToSpace(ctx, knowledgesql.MoveDescendantToSpaceParams{ID: n.ID, SpaceID: target.ID, Number: number})
		}
		if err != nil {
			return 0, err
		}
	}
	return len(nodes), nil
}

// DeletePage elimina (logicamente) una pagina; le sottopagine salgono al genitore. Un
// documento controllato già approvato non si elimina: si rende obsoleto (è un'evidenza).
func (s *Service) DeletePage(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) error {
	el, sp, k, err := s.loadPage(ctx, tx, actor, ref, true)
	if err != nil {
		return err
	}
	if !sp.Rights.Write {
		return engine.ErrForbidden
	}
	if k.controlled && k.approvedVersion != nil {
		return engine.InvalidCode("validation.knowledge.controlled_delete", "page", "un documento controllato approvato non si elimina: rendilo obsoleto")
	}
	if l, err := activeLock(ctx, tx, el.ID, actor.MemberID); err != nil {
		return err
	} else if l != nil && !l.Mine {
		return &LockedError{Lock: l}
	}
	q := knowledgesql.New(tx)
	if err := q.ReparentChildren(ctx, knowledgesql.ReparentChildrenParams{ParentID: el.ID, NewParentID: el.ParentID}); err != nil {
		return err
	}
	if err := q.SoftDeletePage(ctx, knowledgesql.SoftDeletePageParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	if err := q.DeletePageLocks(ctx, el.ID); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "page.delete", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		SpaceID string `json:"space_id"`
	}{sp.ID})
}
