package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// projectParts restituisce le parti del progetto: chi le segue, stima di costo, quota di budget e consumato.
func (s *Server) projectParts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.Projects.GetParts(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// planItemPart restituisce il quadro della parte limitato a un work package.
func (s *Server) planItemPart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.Projects.GetPart(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// setPlanItemPart scrive la stima di costo (chi pianifica la parte) e la quota di budget (chi pianifica il progetto) di un work package. La somma delle quote non supera il budget approvato, quando c'è.
func (s *Server) setPlanItemPart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PartMoney
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.Projects.SetPartMoney(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// planItemPartBoard restituisce il cruscotto di un work package.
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
