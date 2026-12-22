package epic

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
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
