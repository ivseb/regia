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
	m.HandleFunc("GET "+path, s.SessionOnly(s.programMandates))
	m.HandleFunc("POST "+path, s.SessionOnly(s.prepareProgramTest))
	m.HandleFunc("POST "+path+"/{id}/submit", s.SessionOnly(s.submitProgramPreparation))
}

// programMandates elenca i mandati su cui il membro può preparare i test di programma.
func (s *Server) programMandates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return testmgmt.Mandates(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// prepareProgramTest prepara i test di programma di un mandato e restituisce l'identificativo della preparazione.
func (s *Server) prepareProgramTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in testmgmt.Preparation
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (any, error) {
		id, err := s.TestManagement.Prepare(r.Context(), tx, shared.ActorOf(r, p), in)
		return idDTO{ID: id}, err
	})
}

// submitProgramPreparation invia una preparazione dei test di programma e risponde senza contenuto.
func (s *Server) submitProgramPreparation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.TestManagement.SubmitPrepared(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
