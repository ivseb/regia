package configuration

import (
	"encoding/json"
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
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
	mux.HandleFunc("GET "+base, shared.InTenant(s.listProposals))
	mux.HandleFunc("GET "+base+"/{id}", shared.InTenant(s.getProposal))
	mux.HandleFunc("POST "+base+"/{id}/approve", shared.InTenant(s.approveProposal))
	mux.HandleFunc("POST "+base+"/{id}/reject", shared.InTenant(s.rejectProposal))
	mux.HandleFunc("POST "+base+"/{id}/withdraw", shared.InTenant(s.withdrawProposal))
	mux.HandleFunc("GET /api/v1/config-sensitive", shared.InTenant(shared.InternalOnly(s.getSensitive)))
	mux.HandleFunc("PUT /api/v1/config-sensitive", shared.InTenant(s.putSensitive))
}

// SubmitJSON è tenantJSON per le rotte che salvano una voce sensibile: passa da SubmitOrApply.
// Applicata, risponde come la rotta di prima (status e corpo di Apply); proposta, 202.
func (s *Server) SubmitJSON(w http.ResponseWriter, r *http.Request, p *auth.Principal, kind, key string, payload any, status int) {
	var sub *engine.Submission
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		sub, err = s.FourEyes.SubmitOrApply(r.Context(), tx, shared.ActorOf(r, p), kind, key, payload)
		return err
	})
	s.submitReply(w, r, sub, err, status)
}

func (s *Server) submitReply(w http.ResponseWriter, r *http.Request, sub *engine.Submission, err error, status int) {
	var wp *ProblemsErr
	switch {
	case errors.As(err, &wp):
		s.ProblemsError(w, r, wp.Err, wp.Problems)
	case errors.Is(err, approval.ErrPolicyChanged):
		shared.WriteProblem(w, r, http.StatusConflict, "approval.policy_changed", err.Error())
	case err != nil:
		s.EngineError(w, r, err)
	case sub.ProposalID != "":
		shared.WriteJSON(w, http.StatusAccepted, proposedOut{Proposed: true, ProposalID: sub.ProposalID})
	case status == http.StatusNoContent:
		w.WriteHeader(http.StatusNoContent)
	default:
		shared.WriteJSON(w, status, sub.Value)
	}
}

// ProblemsErr porta con l'errore l'elenco dei problemi di un processo (la pubblicazione li mostra).
type ProblemsErr struct {
	Err      error            `json:"-"`
	Problems []engine.Problem `json:"-"`
}

// Error conserva il messaggio della causa per il registro degli errori.
func (e *ProblemsErr) Error() string { return e.Err.Error() }

// Unwrap consente di riconoscere la causa anche in presenza di più problemi di validazione.
func (e *ProblemsErr) Unwrap() error { return e.Err }

// listProposals elenca le proposte di modifica di configurazione che chi chiama può vedere (le sue e quelle del suo perimetro).
// Si filtra con `status`, `kind`, `key`, `mine=1` (solo le sue) e `todo=1` (solo quelle che può approvare).
func (s *Server) listProposals(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := engine.ProposalFilter{Status: q.Get("status"), Kind: q.Get("kind"), Key: q.Get("key"), Mine: q.Get("mine") == "1", ToDo: q.Get("todo") == "1"}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.FourEyes.Proposals(r.Context(), tx, shared.ActorOf(r, p), f)
		return itemsOut[engine.Proposal]{Items: items}, err
	})
}

// getProposal restituisce una proposta di modifica di configurazione.
func (s *Server) getProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.Proposal, error) {
		return s.FourEyes.ProposalByID(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// approveProposal approva una proposta di modifica di configurazione e la mette in vigore con l'input conservato.
// Non può approvare chi l'ha preparata (salvo l'amministratore); se nel frattempo la voce è cambiata la proposta risulta superata (409 `four_eyes.stale`) e va rifatta.
func (s *Server) approveProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var d *engine.Decision
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		d, err = s.FourEyes.Approve(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return err
	})
	switch {
	case errors.Is(err, approval.ErrPolicyChanged):
		shared.WriteProblem(w, r, http.StatusConflict, "approval.policy_changed", err.Error())
	case err != nil:
		s.EngineError(w, r, err)
	case d.Stale:
		// La proposta è stata segnata «superata» (la transazione è confermata): va rifatta.
		shared.WriteProblem(w, r, http.StatusConflict, "four_eyes.stale", engine.ErrProposalStale.Error())
	default:
		shared.WriteJSON(w, http.StatusOK, d.Proposal)
	}
}

// rejectProposal respinge una proposta di modifica di configurazione; la motivazione (`note`) è obbligatoria.
func (s *Server) rejectProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Proposal, error) {
		return s.FourEyes.Reject(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

// withdrawProposal ritira una proposta di modifica di configurazione: lo fa chi l'ha preparata o, d'ufficio, chi amministra l'organizzazione.
func (s *Server) withdrawProposal(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Proposal, error) {
		return s.FourEyes.Withdraw(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// getSensitive elenca le voci di configurazione sensibili, cioè quelle che per chi non amministra richiedono la seconda approvazione dei quattro occhi. Solo per utenti interni.
func (s *Server) getSensitive(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.SensitiveSettings, error) {
		return s.FourEyes.Settings(r.Context(), tx)
	})
}

// putSensitive sostituisce l'elenco delle voci di configurazione sensibili (`kinds`). Solo per `tenant.admin`.
func (s *Server) putSensitive(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Kinds []string `json:"kinds"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.SensitiveSettings, error) {
		return s.FourEyes.SaveSettings(r.Context(), tx, shared.ActorOf(r, p), in.Kinds)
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
