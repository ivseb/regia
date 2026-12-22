package element

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
)

// InInitialPhase dice se l'elemento è ancora nella fase iniziale del suo percorso (quella in cui nasce).
// Un tipo senza fase iniziale dichiarata conta sempre come iniziale: non c'è un percorso da cui sia uscito.
func (s *Service) InInitialPhase(ctx context.Context, tx pgx.Tx, el *core.Element) (bool, error) {
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return false, err
	}
	if fl.W == nil || fl.W.Initial == "" {
		return true, nil
	}
	return el.State == fl.W.Initial, nil
}
