package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops"
	"regia/internal/platform/auth"
)

// Viste per ambiente: la matrice applicazioni × ambienti (scheda «Applicazioni» e scheda
// dell'applicazione) e la sicurezza per ambiente (Vulnerabilità → «Per ambiente»).

func (s *Server) envRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/devsecops/envs", inTenant(s.envList))
	mux.HandleFunc("GET /api/v1/devsecops/env-matrix", inTenant(s.envMatrix))
	mux.HandleFunc("GET /api/v1/devsecops/installations", inTenant(s.envInstallations))
	mux.HandleFunc("GET /api/v1/devsecops/vuln/by-env", inTenant(s.vulnByEnv))
	mux.HandleFunc("GET /api/v1/devsecops/promotion", inTenant(s.envPromotion))
	mux.HandleFunc("GET /api/v1/devsecops/config/branches", inTenant(s.envBranches))
	mux.HandleFunc("PUT /api/v1/devsecops/config/branches", inTenant(s.envSaveBranches))
}

func (s *Server) envPromotion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	app := r.URL.Query().Get("application")
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.dso.Promotions(r.Context(), tx, actorOf(r, p), app)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) envBranches(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.Branches(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) envSaveBranches(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in devsecops.BranchSettings
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.SaveBranches(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) envMatrix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	fl := devsecops.MatrixFilter{Team: q.Get("team"), Application: q.Get("application"), Mine: q.Get("mine") == "1", Q: q.Get("q"), Origin: q.Get("origin")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.EnvMatrix(r.Context(), tx, actorOf(r, p), fl)
	})
}

func (s *Server) envInstallations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	fl := devsecops.InstallationFilter{Team: q.Get("team"), Origin: q.Get("origin"), Env: q.Get("environment"), Q: q.Get("q"), Exposure: q.Get("exposure"), Retired: q.Get("retired") == "1"}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.AllInstallations(r.Context(), tx, actorOf(r, p), fl)
	})
}

func (s *Server) vulnByEnv(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.EnvSecurity(r.Context(), tx, actorOf(r, p), vulnFilter(r, p))
	})
}

func (s *Server) envList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		envs, err := s.dso.Envs(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": envs}, err
	})
}
