package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

func (s *Server) projectBaselines(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.Baselines(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemList(items), err
	})
}

// createBaseline fissa la prima baseline del piano (le altre nascono dalle change request).
func (s *Server) createBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in noteInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.Baseline, error) {
		return s.Projects.CreateBaseline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Note)
	})
}

func (s *Server) planBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Baseline, error) {
		return s.Projects.GetBaseline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) projectChangeRequests(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.ChangeRequests(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemList(items), err
	})
}

func (s *Server) createChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ChangeRequestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.CreateChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) changeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.ChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) submitChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in submitInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.SubmitChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

func (s *Server) withdrawChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.WithdrawChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
