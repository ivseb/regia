package demand

import (
	"context"
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
)

func (s *Server) tabRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/summary", shared.InTenant(s.requestSummary))
	s.budgetTabRoutes(mux)
	mux.HandleFunc("GET /api/v1/architecture/applications/{ref}/360", shared.InTenant(s.application360))
}

// soft dice se un errore va tollerato (il blocco manca) o propagato.
func soft(err error) (bool, error) {
	if err == nil {
		return true, nil
	}
	if errors.Is(err, engine.ErrForbidden) || errors.Is(err, engine.ErrNotFound) {
		return false, nil
	}
	return false, err
}

// briefOnly dice se l'elemento di un tipo con lettura propria si vede solo in breve: l'attore non legge il tipo
// e non è coinvolto in quell'elemento.
func (s *Server) briefOnly(ctx context.Context, tx pgx.Tx, actor engine.Actor, typeKey, id string) (bool, error) {
	if engine.CanReadType(actor, typeKey) {
		return false, nil
	}
	ok, err := s.Engine.CanRead(ctx, tx, actor, id)
	return !ok, err
}
