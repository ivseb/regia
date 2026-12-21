package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// «Quattro occhi» sulle modifiche sensibili (docs/development/four-eyes.md).
//
//	GET  /api/v1/config-proposals[?status=pending|all|…&kind=<voce>&key=<oggetto>&mine=1&todo=1] → {items}
//	GET  /api/v1/config-proposals/{id}          → proposta con «Cosa cambia», prima e dopo
//	POST /api/v1/config-proposals/{id}/approve  → proposta (409 se l'oggetto è cambiato: va rifatta)
//	POST /api/v1/config-proposals/{id}/reject   {note} (obbligatoria)
//	POST /api/v1/config-proposals/{id}/withdraw (solo chi l'ha proposta)
//	GET  /api/v1/config-sensitive               → {items: [{kind, area, enabled, default}], customized}
//	PUT  /api/v1/config-sensitive               {kinds: [...]} (solo tenant.admin)
//
// Le rotte che salvano una voce sensibile rispondono 202 con {proposed: true, proposal_id} se la
// modifica non è stata applicata ma proposta.
func (s *Server) fourEyesRoutes(mux *http.ServeMux) {
	s.registerSensitive()
	const base = "/api/v1/config-proposals"
	mux.HandleFunc("GET "+base, inTenant(s.listProposals))
	mux.HandleFunc("GET "+base+"/{id}", inTenant(s.getProposal))
	mux.HandleFunc("POST "+base+"/{id}/approve", inTenant(s.approveProposal))
	mux.HandleFunc("POST "+base+"/{id}/reject", inTenant(s.rejectProposal))
	mux.HandleFunc("POST "+base+"/{id}/withdraw", inTenant(s.withdrawProposal))
	mux.HandleFunc("GET /api/v1/config-sensitive", inTenant(internalOnly(s.getSensitive)))
	mux.HandleFunc("PUT /api/v1/config-sensitive", inTenant(s.putSensitive))
}

// submitJSON è tenantJSON per le rotte che salvano una voce sensibile: passa da SubmitOrApply.
// Applicata, risponde come la rotta di prima (status e corpo di Apply); proposta, 202.
func (s *Server) submitJSON(w http.ResponseWriter, r *http.Request, p *auth.Principal, kind, key string, payload any, status int) {
	var sub *engine.Submission
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		sub, err = s.fe.SubmitOrApply(r.Context(), tx, actorOf(r, p), kind, key, payload)
		return err
	})
	s.submitReply(w, r, sub, err, status)
}

func (s *Server) submitReply(w http.ResponseWriter, r *http.Request, sub *engine.Submission, err error, status int) {
	var wp *problemsErr
	switch {
	case errors.As(err, &wp):
		s.problemsError(w, r, wp.err, wp.problems)
	case errors.Is(err, approval.ErrPolicyChanged):
		writeProblem(w, r, http.StatusConflict, "approval.policy_changed", err.Error())
	case err != nil:
		s.engineError(w, r, err)
	case sub.ProposalID != "":
		writeJSON(w, http.StatusAccepted, map[string]any{"proposed": true, "proposal_id": sub.ProposalID})
	case status == http.StatusNoContent:
		w.WriteHeader(http.StatusNoContent)
	default:
		writeJSON(w, status, sub.Value)
	}
}

// problemsErr porta con l'errore l'elenco dei problemi di un processo (la pubblicazione li mostra).
type problemsErr struct {
	err      error
	problems []engine.Problem
}

func (e *problemsErr) Error() string { return e.err.Error() }
func (e *problemsErr) Unwrap() error { return e.err }

func (s *Server) listProposals(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := engine.ProposalFilter{Status: q.Get("status"), Kind: q.Get("kind"), Key: q.Get("key"), Mine: q.Get("mine") == "1", ToDo: q.Get("todo") == "1"}
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.fe.Proposals(r.Context(), tx, actorOf(r, p), f)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) getProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.Proposal, error) {
		return s.fe.ProposalByID(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) approveProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var d *engine.Decision
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		d, err = s.fe.Approve(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return err
	})
	switch {
	case errors.Is(err, approval.ErrPolicyChanged):
		writeProblem(w, r, http.StatusConflict, "approval.policy_changed", err.Error())
	case err != nil:
		s.engineError(w, r, err)
	case d.Stale:
		// La proposta è stata segnata «superata» (la transazione è confermata): va rifatta.
		writeProblem(w, r, http.StatusConflict, "four_eyes.stale", engine.ErrProposalStale.Error())
	default:
		writeJSON(w, http.StatusOK, d.Proposal)
	}
}

func (s *Server) rejectProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Proposal, error) {
		return s.fe.Reject(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) withdrawProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Proposal, error) {
		return s.fe.Withdraw(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) getSensitive(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.SensitiveSettings, error) {
		return s.fe.Settings(r.Context(), tx)
	})
}

func (s *Server) putSensitive(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Kinds []string `json:"kinds"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.SensitiveSettings, error) {
		return s.fe.SaveSettings(r.Context(), tx, actorOf(r, p), in.Kinds)
	})
}

// decodeRaw legge il payload conservato di una proposta.
func decodeRaw[T any](raw json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, engine.InvalidCode("validation.four_eyes.payload", "payload", "la proposta non è leggibile")
	}
	return v, nil
}
