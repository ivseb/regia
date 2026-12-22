package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

func (s *Server) planItemSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.Supplier(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) updatePlanItemSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.SupplierInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.UpdateSupplier(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// createClaim dichiara un SAL del work package del fornitore.
func (s *Server) createClaim(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ClaimInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.CreateClaim(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

type decisionInput struct {
	Outcome string `json:"outcome"` // accepted | rejected
	Note    string `json:"note"`
}

func (s *Server) decideClaim(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in decisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.DecideClaim(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Outcome, in.Note)
	})
}

func (s *Server) createDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.DeliverableInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.CreateDeliverable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deliverDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in noteInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.Deliver(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) decideDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in decisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.DecideDeliverable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Outcome, in.Note)
	})
}

func (s *Server) planItemContracts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.ContractOptions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return itemList(items), err
	})
}
