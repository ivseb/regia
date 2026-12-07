package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

// I cinque pannelli DevSecOps. Il server manda codici e numeri: le frasi le compone la pagina, nella lingua
// di chi legge.

func (s *Server) boardRoutes(mux *http.ServeMux) {
	read := func(path string, f func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error)) {
		mux.HandleFunc("GET /api/v1/devsecops/"+path, inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
			tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) { return f(tx, r, actorOf(r, p), boardFilter(r)) })
		}))
	}
	read("decisions", func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.DecisionsOf(r.Context(), tx, a, fl)
	})
	read("development", func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.DevelopmentOf(r.Context(), tx, a, fl)
	})
	read("development/updates", func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.UpdatesOf(r.Context(), tx, a, fl)
	})
	read("release-board", func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.ReleaseBoardOf(r.Context(), tx, a, fl)
	})
	read("interventions", func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.InterventionsOf(r.Context(), tx, a, devsecops.InterventionFilter{MatrixFilter: fl, Severity: r.URL.Query().Get("severity")})
	})
	read("journeys", func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		items, err := s.dso.JourneysOf(r.Context(), tx, a, fl.Application)
		return map[string]any{"items": items}, err
	})
	read("signals", func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		items, err := s.dso.SignalsOf(r.Context(), tx, a, fl)
		return map[string]any{"items": items}, err
	})
	mux.HandleFunc("POST /api/v1/devsecops/releases/{id}/certify", inTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
			return s.dso.CertifyRelease(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		})
	}))
}

func boardFilter(r *http.Request) devsecops.MatrixFilter {
	q := r.URL.Query()
	return devsecops.MatrixFilter{Team: q.Get("team"), Application: q.Get("application"), Mine: q.Get("mine") == "1", Q: q.Get("q"), Origin: q.Get("origin")}
}
