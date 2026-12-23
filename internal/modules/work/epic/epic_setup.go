package epic

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/boardsql"
)

// L'epic parte con la sua prima story (migrazione: nessuna).
//
// L'epic nasce «da fare» e restava lì anche a lavoro finito: «Avvia» lo dovevano premere a mano, e
// senza «In corso» non c'era «Chiudi l'epic». Quando un elemento di lavoro figlio dell'epic (story,
// task, bug) entra in una fase in corso o fatta e l'epic è ancora da fare, l'epic passa da sola alla
// prima fase in corso del suo processo raggiungibile da lì. Il passaggio è del motore (System) e sta in
// un savepoint: se il processo dell'epic non lo prevede, o un controllo lo ferma, l'epic resta dov'è e
// il passaggio della story non ne risente.

// StartEpic avvia l'epic quando la sua prima story parte.
func (s *Service) StartEpic(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	el := ev.Element
	if el.ParentID == nil || el.TypeKey == core.TypeEpic || el.TypeKey == core.TypeSprint || (el.StateCategory != "in_progress" && el.StateCategory != "done") {
		return nil
	}
	epic, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, *el.ParentID)
	if errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if epic.TypeKey != core.TypeEpic || epic.StateID == nil || epic.StateCategory != "todo" {
		return nil
	}
	states, _, err := s.Eng.Phases(ctx, tx, epic)
	if err != nil {
		return err
	}
	sys := ev.Actor
	sys.Permissions = append(slices.Clone(ev.Actor.Permissions), "element.read", "element.write")
	for _, st := range states {
		if st.Category != "in_progress" || st.OffPath {
			continue
		}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := s.Eng.Transition(ctx, sp, sys, epic.ID, st.Name, "", engine.TransitionOpts{System: true}); err != nil {
			if rbErr := sp.Rollback(ctx); rbErr != nil {
				return rbErr
			}
			continue
		}
		return sp.Commit(ctx)
	}
	return nil
}

// LinkEpicsComplete: finiti tutti gli epic di un work package, il work package passa alla fase
// conclusa. Di partenza è spento: chi segue il progetto può voler verificare prima di chiudere.
const LinkEpicsComplete = "epics_complete_work_package"

// CompletePackages fa avanzare i work package di cui è finito l'ultimo epic.
func (s *Service) CompletePackages(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != core.TypeEpic || ev.Element.StateCategory != "done" {
		return nil
	}
	link, err := s.Eng.LinkOf(ctx, tx, LinkEpicsComplete)
	if err != nil || !link.Enabled {
		return err
	}
	ids, err := boardsql.New(tx).PackagesOfEpic(ctx, ev.Element.ID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		epics, err := EpicsOfWorkPackage(ctx, tx, id)
		if err != nil {
			return err
		}
		if p, err := EpicProgress(ctx, tx, epics); err != nil {
			return err
		} else if p.Open > 0 {
			continue
		}
		wp, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, id)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if wp.StateCategory == "done" || wp.StateCategory == "cancelled" {
			continue
		}
		if err := s.completePackage(ctx, tx, ev.Actor, wp, link); err != nil {
			return err
		}
	}
	return nil
}

// completePackage porta il work package alla fase scelta, o alla prima conclusa del suo percorso. Un
// work package accettato di cui nessuno ha premuto «Avvia» non ci arriva con un passaggio solo:
// allora attraversa le fasi in mezzo, una alla volta.
func (s *Service) completePackage(ctx context.Context, tx pgx.Tx, actor engine.Actor, wp *engine.Element, link engine.LinkSetting) error {
	states, _, err := s.Eng.Phases(ctx, tx, wp)
	if err != nil {
		return err
	}
	path := slices.DeleteFunc(slices.Clone(states), func(st engine.State) bool { return st.OffPath })
	cur, to := engine.PathIndex(path, wp.State), engine.PathIndex(path, link.ToPhase)
	if link.ToPhase == "" {
		to = slices.IndexFunc(path, func(st engine.State) bool { return st.Category == "done" })
	}
	if cur < 0 || to <= cur {
		return nil
	}
	if moved, err := s.Eng.Follow(ctx, tx, actor, wp.ID, path[to].Name); err != nil || moved {
		return err
	}
	for _, st := range path[cur+1 : to+1] {
		if _, err := s.Eng.Follow(ctx, tx, actor, wp.ID, st.Name); err != nil {
			return err
		}
	}
	return nil
}
