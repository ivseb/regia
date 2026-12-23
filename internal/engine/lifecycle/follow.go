package lifecycle

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
)

// Follow porta un elemento collegato nella fase indicata, con un passaggio di sistema. Sta in un
// savepoint: se il suo processo non lo prevede o un controllo lo ferma, l'elemento resta dov'è e
// ciò che lo ha fatto muovere non ne risente. Dice se si è mosso.
func (s *Service) Follow(ctx context.Context, tx pgx.Tx, actor core.Actor, id, phase string) (bool, error) {
	sys := actor
	sys.Permissions = append(slices.Clone(actor.Permissions), "element.read", "element.write")
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, err
	}
	if _, err := s.Transition(ctx, sp, sys, id, phase, "", automation.TransitionOpts{System: true}); err != nil {
		return false, sp.Rollback(ctx)
	}
	return true, sp.Commit(ctx)
}
