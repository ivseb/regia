package testmgmt

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
)

// PreparationRoutes riserva alla sessione di un membro la consultazione dei mandati, la preparazione e l’invio dei test di programma.
func (s *Server) PreparationRoutes(m *http.ServeMux) {
	const path = "/api/v1/testing/program-preparation"
	m.HandleFunc("GET "+path, s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
			return testmgmt.Mandates(r.Context(), tx, shared.ActorOf(r, p))
		})
	}))
	m.HandleFunc("POST "+path, s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in testmgmt.Preparation
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
			id, err := s.TestManagement.Prepare(r.Context(), tx, shared.ActorOf(r, p), in)
			return map[string]string{"id": id}, err
		})
	}))
	m.HandleFunc("POST "+path+"/{id}/submit", s.SessionOnly(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
			return nil, s.TestManagement.SubmitPrepared(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		})
	}))
}
