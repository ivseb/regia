package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// La parte del progetto (modules/projects/parte.go): chi la segue, stima di costo, quota di budget, consumato.
//
//	GET /api/v1/projects/{ref}/parts     le parti del progetto con le somme
//	GET /api/v1/plan-items/{id}/part     la parte di un work package
//	PUT /api/v1/plan-items/{id}/part     stima di costo (chi segue la parte) e quota di budget (chi coordina)
//	GET /api/v1/plan-items/{id}/part/board   il cruscotto: conti nel tempo, persone, rischi
//	GET /api/v1/project-parts/mine       le parti che seguo, su tutti i progetti aperti

func (s *Server) projectParts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.proj.GetParts(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) planItemPart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.proj.GetPart(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) setPlanItemPart(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PartMoney
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Parts, error) {
		return s.proj.SetPartMoney(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) planItemPartBoard(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.PartBoard, error) {
		return s.proj.GetPartBoard(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) myProjectParts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.MyParts, error) {
		return s.proj.GetMyParts(r.Context(), tx, actorOf(r, p))
	})
}
