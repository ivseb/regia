package api

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// I pannelli DevSecOps. Il server manda codici e numeri: le frasi le compone la pagina, nella lingua
// di chi legge.

func (s *Server) boardRoutes(mux *http.ServeMux) {
	type board = func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error)
	serve := func(f board) func(http.ResponseWriter, *http.Request, *auth.Principal) {
		return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
			tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) { return f(tx, r, actorOf(r, p), boardFilter(r)) })
		}
	}
	read := func(f board) http.HandlerFunc { return inTenant(serve(f)) }
	mux.HandleFunc("GET /api/v1/devsecops/delivery-summary", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.DeliveryDesk(r.Context(), tx, a, fl)
	}))
	mux.HandleFunc("GET /api/v1/devsecops/pipelines", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		return s.dso.PipelineDesk(r.Context(), tx, a, fl, q.Get("status"), q.Get("service"), offset)
	}))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/exposure", reads(rbac.VulnRead, serve(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		return s.dso.ExposureDesk(r.Context(), tx, a, fl, q.Get("status"), offset)
	})))
	mux.HandleFunc("GET /api/v1/devsecops/dashboard", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		days := 0
		if v := r.URL.Query().Get("days"); v != "" {
			var err error
			if days, err = strconv.Atoi(v); err != nil || days <= 0 {
				return nil, engine.InvalidValue("days", "il periodo è un numero di giorni")
			}
		}
		return s.dso.ServiceDashboardOf(r.Context(), tx, a, fl, days)
	}))
	mux.HandleFunc("GET /api/v1/devsecops/decisions", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.DecisionsOf(r.Context(), tx, a, fl)
	}))
	mux.HandleFunc("GET /api/v1/devsecops/development", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.DevelopmentOf(r.Context(), tx, a, fl)
	}))
	mux.HandleFunc("GET /api/v1/devsecops/development/updates", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.UpdatesOf(r.Context(), tx, a, fl)
	}))
	mux.HandleFunc("GET /api/v1/devsecops/release-board", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.ReleaseBoardOf(r.Context(), tx, a, fl)
	}))
	// Gli interventi sono le vulnerabilità viste per rimedio (pacchetto, CVE, scadenza): di chi le legge.
	mux.HandleFunc("GET /api/v1/devsecops/interventions", reads(rbac.VulnRead, serve(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		return s.dso.InterventionsOf(r.Context(), tx, a, devsecops.InterventionFilter{MatrixFilter: fl, Severity: r.URL.Query().Get("severity")})
	})))
	mux.HandleFunc("GET /api/v1/devsecops/journeys", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		items, err := s.dso.JourneysOf(r.Context(), tx, a, fl.Application)
		return map[string]any{"items": items}, err
	}))
	mux.HandleFunc("GET /api/v1/devsecops/signals", read(func(tx pgx.Tx, r *http.Request, a engine.Actor, fl devsecops.MatrixFilter) (any, error) {
		items, err := s.dso.SignalsOf(r.Context(), tx, a, fl)
		return map[string]any{"items": items}, err
	}))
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
