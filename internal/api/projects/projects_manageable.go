package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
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
	mux.HandleFunc("DELETE /api/v1/projects/{ref}/requests/{request}", shared.InTenant(s.detachRequest))
	mux.HandleFunc("POST /api/v1/plan-items/{id}/epics", shared.InTenant(s.linkItemEpic))
	mux.HandleFunc("DELETE /api/v1/plan-items/{id}/epics/{epic}", shared.InTenant(s.unlinkItemEpic))
	mux.HandleFunc("PATCH /api/v1/deliverables/{id}", shared.InTenant(s.updateDeliverable))
}

// detachRequest toglie una richiesta da un progetto; dopo, la richiesta può essere collegata a un altro progetto. Solo per chi pianifica.
// La richiesta da cui il progetto è nato non si toglie se i work package nati dai suoi impatti sono già avviati; quelli già creati restano nel progetto.
func (s *Server) detachRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.DetachRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("request"))
	})
}

// itemEpicGuard: chi pianifica il progetto del work package (lo stesso permesso del resto del piano).
func (s *Server) itemEpicGuard(r *http.Request, tx pgx.Tx, p *auth.Principal) error {
	ok, err := s.Projects.CanPlanItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	if err != nil {
		return err
	}
	if !ok {
		return engine.ErrForbidden
	}
	return nil
}

// linkItemEpic collega un'epic esistente al work package agile e restituisce la voce aggiornata. Serve poter pianificare il progetto del work package.
func (s *Server) linkItemEpic(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in epicInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		if err := s.itemEpicGuard(r, tx, p); err != nil {
			return nil, err
		}
		if _, err := s.Work.LinkEpic(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Epic); err != nil {
			return nil, err
		}
		return s.Projects.ItemView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// unlinkItemEpic stacca un'epic dal work package agile e restituisce la voce aggiornata. Serve poter pianificare il progetto del work package.
func (s *Server) unlinkItemEpic(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		if err := s.itemEpicGuard(r, tx, p); err != nil {
			return nil, err
		}
		if err := s.Work.UnlinkEpic(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), r.PathValue("epic")); err != nil {
			return nil, err
		}
		return s.Projects.ItemView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// updateDeliverable cambia titolo, scadenza e milestone di un deliverable del fornitore finché non è consegnato né accettato (da consegnare o respinto). Solo per chi pianifica il progetto.
func (s *Server) updateDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.DeliverableEdit
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.UpdateDeliverable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}
