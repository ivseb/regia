package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

func (s *Server) projectParts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.Projects.GetParts(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) planItemPart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.Projects.GetPart(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) setPlanItemPart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PartMoney
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.Projects.SetPartMoney(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) planItemPartBoard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.PartBoard, error) {
		return s.Projects.GetPartBoard(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// myProjectParts elenca le parti dei progetti aperti in cui chi chiama ha un ruolo che pianifica la parte.
func (s *Server) myProjectParts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.MyParts, error) {
		return s.Projects.GetMyParts(r.Context(), tx, shared.ActorOf(r, p))
	})
}
