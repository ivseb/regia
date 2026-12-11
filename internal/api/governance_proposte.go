package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/governance"
	"regia/internal/platform/auth"
)

// «Proponi al comitato» (verifica di usabilità, C33; modulo governance/proposte.go).
func (s *Server) proposteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/governance/requests/{ref}/proposals", inTenant(s.listCommitteeProposals))
	mux.HandleFunc("POST /api/v1/governance/requests/{ref}/proposals", inTenant(s.createCommitteeProposal))
	mux.HandleFunc("POST /api/v1/governance/proposals/{id}/add", inTenant(s.addCommitteeProposal))
	mux.HandleFunc("POST /api/v1/governance/proposals/{id}/decline", inTenant(s.declineCommitteeProposal))
	mux.HandleFunc("POST /api/v1/governance/proposals/{id}/withdraw", inTenant(s.withdrawCommitteeProposal))
}

// withdrawCommitteeProposal: chi ha fatto la proposta la ritira finché è in attesa.
func (s *Server) withdrawCommitteeProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.ProposalsView, error) {
		return s.gov.WithdrawProposal(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) listCommitteeProposals(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	govJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*governance.ProposalsView, error) {
		return s.gov.Proposals(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) createCommitteeProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		BodyID string `json:"body_id"`
		Ask    string `json:"ask"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*governance.ProposalsView, error) {
		return s.gov.Propose(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.BodyID, in.Ask)
	})
}

func (s *Server) addCommitteeProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MeetingID string `json:"meeting_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*governance.Meeting, error) {
		return s.gov.AddProposal(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.MeetingID)
	})
}

func (s *Server) declineCommitteeProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	govJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]bool, error) {
		return map[string]bool{"ok": true}, s.gov.DeclineProposal(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Note)
	})
}
