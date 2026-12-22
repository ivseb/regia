package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// listPrograms elenca i programmi con i numeri aggregati; closed=true include anche i chiusi.
func (s *Server) listPrograms(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.Programs(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("closed") == "true")
		return itemList(items), err
	})
}

// createProgram crea un programma; chi lo crea ne è il program manager.
func (s *Server) createProgram(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ProgramInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Projects.CreateProgram(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// programView restituisce la pagina del programma: numeri aggregati, progetti e roadmap.
func (s *Server) programView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.ProgramView, error) {
		return s.Projects.Program(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// setProjectProgram mette il progetto in un programma (program vuoto lo toglie).
func (s *Server) setProjectProgram(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in programInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ref, err := s.Projects.SetProgram(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Program)
		return programOut{Program: ref}, err
	})
}

// setProjectTolerance salva le tolleranze del progetto (giorni e budget) e ricontrolla il piano; con tolleranze più strette la change request può nascere subito.
func (s *Server) setProjectTolerance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ToleranceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.SetTolerance(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}
