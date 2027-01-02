package work

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
)

// releasePlanFilter legge release_plan: l'id di un piano di rilascio aperto, o «none» per le voci che non stanno in
// nessuno. Valgono solo i piani che chi guarda può leggere, gli stessi che il filtro gli propone: un piano nascosto non
// esiste, e per «none» le sue voci contano come senza piano.
func (s *Server) releasePlanFilter(r *http.Request, p *auth.Principal, tx pgx.Tx) (work.PlanFilter, error) {
	plan := r.URL.Query().Get("release_plan")
	if plan == "" {
		return work.PlanFilter{}, nil
	}
	if s.DevSecOps == nil {
		return work.PlanFilter{}, engine.ErrNotFound
	}
	scope, err := s.DevSecOps.ScopeBoard(r.Context(), tx, shared.ActorOf(r, p))
	if err != nil {
		return work.PlanFilter{}, err
	}
	ids := make([]string, 0, len(scope.Plans))
	for _, x := range scope.Plans {
		if x.ID == plan {
			return work.PlanFilter{IDs: []string{plan}}, nil
		}
		ids = append(ids, x.ID)
	}
	if plan != "none" {
		return work.PlanFilter{}, engine.NotFound("release_plan", "", "piano di rilascio inesistente")
	}
	return work.PlanFilter{IDs: ids, None: true}, nil
}
