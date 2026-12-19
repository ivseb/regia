package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
)

func (s *Server) preparationRoutes(m *http.ServeMux) {
	const path = "/api/v1/testing/program-preparation"
	m.HandleFunc("GET "+path, s.sessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
			return testmgmt.Mandates(r.Context(), tx, actorOf(r, p))
		})
	}))
	m.HandleFunc("POST "+path, s.sessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in testmgmt.Preparation
		if !decodeJSON(w, r, &in) {
			return
		}
		tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
			id, err := s.tm.Prepare(r.Context(), tx, actorOf(r, p), in)
			return map[string]string{"id": id}, err
		})
	}))
	m.HandleFunc("POST "+path+"/{id}/submit", s.sessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
			return nil, s.tm.SubmitPrepared(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		})
	}))
}
