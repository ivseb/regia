package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// Schede dei progetti: ciò che si vedeva e ora si gestisce.
//
//	DELETE /api/v1/projects/{ref}/requests/{request}   toglie una richiesta dal progetto (chi pianifica)
//	POST   /api/v1/plan-items/{id}/epics               collega un'epic che c'è al work package agile
//	DELETE /api/v1/plan-items/{id}/epics/{epic}        stacca l'epic dal work package
//	PATCH  /api/v1/deliverables/{id}                   titolo, scadenza e milestone di un deliverable del fornitore
func (s *Server) projectManageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("DELETE /api/v1/projects/{ref}/requests/{request}", inTenant(s.detachRequest))
	mux.HandleFunc("POST /api/v1/plan-items/{id}/epics", inTenant(s.linkItemEpic))
	mux.HandleFunc("DELETE /api/v1/plan-items/{id}/epics/{epic}", inTenant(s.unlinkItemEpic))
	mux.HandleFunc("PATCH /api/v1/deliverables/{id}", inTenant(s.updateDeliverable))
}

func (s *Server) detachRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.proj.DetachRequest(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), r.PathValue("request"))
	})
}

// itemEpicGuard: chi pianifica il progetto del work package (lo stesso permesso del resto del piano).
func (s *Server) itemEpicGuard(r *http.Request, tx pgx.Tx, p *auth.Principal) error {
	ok, err := s.proj.CanPlanItem(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	if err != nil {
		return err
	}
	if !ok {
		return engine.ErrForbidden
	}
	return nil
}

func (s *Server) linkItemEpic(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Epic string `json:"epic"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		if err := s.itemEpicGuard(r, tx, p); err != nil {
			return nil, err
		}
		if _, err := s.work.LinkEpic(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Epic); err != nil {
			return nil, err
		}
		return s.proj.ItemView(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) unlinkItemEpic(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		if err := s.itemEpicGuard(r, tx, p); err != nil {
			return nil, err
		}
		if err := s.work.UnlinkEpic(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.PathValue("epic")); err != nil {
			return nil, err
		}
		return s.proj.ItemView(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) updateDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.DeliverableEdit
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.proj.UpdateDeliverable(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}
