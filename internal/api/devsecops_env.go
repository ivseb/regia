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
	mux.HandleFunc("GET /api/v1/devsecops/vuln/by-env", inTenant(s.vulnByEnv))
}

func (s *Server) envMatrix(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	fl := devsecops.MatrixFilter{Team: q.Get("team"), Application: q.Get("application"), Mine: q.Get("mine") == "1", Q: q.Get("q")}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.dso.EnvMatrix(r.Context(), tx, actorOf(r, p), fl)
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
