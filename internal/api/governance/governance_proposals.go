package governance

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
)

// «Proponi al comitato» (modulo governance/proposals.go).
func (s *Server) proposalsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/governance/requests/{ref}/proposals", shared.InTenant(s.listCommitteeProposals))
	mux.HandleFunc("POST /api/v1/governance/requests/{ref}/proposals", shared.InTenant(s.createCommitteeProposal))
	mux.HandleFunc("POST /api/v1/governance/proposals/{id}/add", shared.InTenant(s.addCommitteeProposal))
	mux.HandleFunc("POST /api/v1/governance/proposals/{id}/decline", shared.InTenant(s.declineCommitteeProposal))
	mux.HandleFunc("POST /api/v1/governance/proposals/{id}/withdraw", shared.InTenant(s.withdrawCommitteeProposal))
}

// withdrawCommitteeProposal: chi ha fatto la proposta la ritira finché è in attesa.
func (s *Server) withdrawCommitteeProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.ProposalsView, error) {
		return s.GovernanceService.WithdrawProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// listCommitteeProposals elenca le proposte di portare una richiesta davanti agli organi.
func (s *Server) listCommitteeProposals(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.ProposalsView, error) {
		return s.GovernanceService.Proposals(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// createCommitteeProposal propone di portare una richiesta davanti a un organo, con la domanda da porgli.
func (s *Server) createCommitteeProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		BodyID string `json:"body_id"`
		Ask    string `json:"ask"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.ProposalsView, error) {
		return s.GovernanceService.Propose(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.BodyID, in.Ask)
	})
}

// addCommitteeProposal mette una proposta all'ordine del giorno di una seduta e restituisce la seduta.
func (s *Server) addCommitteeProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MeetingID string `json:"meeting_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.GovernanceService.AddProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.MeetingID)
	})
}

// declineCommitteeProposal rifiuta una proposta rivolta a un organo, con una nota.
func (s *Server) declineCommitteeProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]bool, error) {
		return map[string]bool{"ok": true}, s.GovernanceService.DeclineProposal(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}
