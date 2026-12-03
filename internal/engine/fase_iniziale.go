package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// InInitialPhase dice se l'elemento è ancora nella fase iniziale del suo percorso (quella in cui nasce).
// Un tipo senza fase iniziale dichiarata conta sempre come iniziale: non c'è un percorso da cui sia uscito.
func (s *Service) InInitialPhase(ctx context.Context, tx pgx.Tx, el *Element) (bool, error) {
	fl, err := s.flowOf(ctx, tx, el)
	if err != nil {
		return false, err
	}
	if fl.w == nil || fl.w.Initial == "" {
		return true, nil
	}
	return el.State == fl.w.Initial, nil
}
