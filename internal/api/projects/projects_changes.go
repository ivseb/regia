package projects

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
)

// projectBaselines elenca le baseline del progetto, dalla più recente, senza le voci.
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

// planBaseline restituisce una baseline del piano con le sue voci.
func (s *Server) planBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Baseline, error) {
		return s.Projects.GetBaseline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// projectChangeRequests elenca le change request del progetto, dalla più recente.
func (s *Server) projectChangeRequests(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*changeRequestsOut, error) {
		ctx, actor, ref := r.Context(), shared.ActorOf(r, p), r.PathValue("ref")
		items, err := s.Projects.ChangeRequests(ctx, tx, actor, ref)
		if err != nil {
			return nil, err
		}
		cents, err := s.Projects.BudgetInForce(ctx, tx, actor, ref)
		return &changeRequestsOut{Items: items, BudgetInForceCents: cents}, err
	})
}

type changeRequestsOut struct {
	Items []projects.ChangeRequest `json:"items"`
	// BudgetInForceCents: quanto ha oggi il progetto in tutto, per chi vede il budget.
	BudgetInForceCents *int64 `json:"budget_in_force_cents"`
}

// createChangeRequest apre a mano una change request sul piano attuale; serve una baseline.
func (s *Server) createChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ChangeRequestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.CreateChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// changeRequest restituisce una change request del progetto.
func (s *Server) changeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.ChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// submitChangeRequest invia all'approvazione la change request da inviare, con un motivo nuovo se indicato.
func (s *Server) submitChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in submitInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.SubmitChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

// withdrawChangeRequest ritira la change request da inviare o in approvazione; in approvazione annulla anche la richiesta nel motore delle approvazioni. La baseline resta quella in vigore.
func (s *Server) withdrawChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.WithdrawChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}
