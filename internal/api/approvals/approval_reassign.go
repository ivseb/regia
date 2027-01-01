package approvals

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	financehttp "regia/internal/api/finance"
	"regia/internal/api/shared"
	"regia/internal/engine/approval"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Riassegnazione di un passo di approvazione fermo (configurazione delegata):
// chi amministra l'iter sposta un passo aperto su una persona precisa, con motivazione
// (approval.Service.Reassign, internal/engine/approval/reassign.go).
func (s *Server) approvalReassignRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/approvals/steps/{id}/reassign", shared.InTenant(s.reassignStep))
	mux.HandleFunc("POST /api/v1/approvals/steps/{id}/recompute-signers", shared.InTenant(s.recomputeSigners))
	// Ritiro e sollecito di una richiesta di approvazione:
	// approval.Service.Withdraw e Remind (internal/engine/approval/withdraw.go, reminders.go).
	mux.HandleFunc("POST /api/v1/approvals/requests/{id}/withdraw", shared.InTenant(s.withdrawApproval))
	mux.HandleFunc("POST /api/v1/approvals/requests/{id}/remind", shared.InTenant(s.remindApproval))
	// Approvazioni ferme: le richieste aperte degli iter che chi chiama amministra (approval/stalled.go).
	mux.HandleFunc("GET /api/v1/approvals/open", shared.InTenant(s.openApprovals))
	(&financehttp.Server{State: s.State}).ApprovalBudgetRoutes(mux) // righe del budget per chi decide (budget_approvals.go)
	(&financehttp.Server{State: s.State}).BudgetAskRoutes(mux)      // soldi chiesti in più (budget_asks.go)
}

// openApprovals elenca le richieste di approvazione aperte degli iter che chi chiama amministra: prima quelle che nessuno può decidere, poi le scadute, poi le altre dalla più vecchia.
// Chi non amministra nessun iter riceve un elenco vuoto.
func (s *Server) openApprovals(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []approval.OpenItem
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) (err error) {
		items, err = s.Approvals.Open(r.Context(), tx, shared.ActorOf(r, p))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, openApprovalsResponse{items})
}

// withdrawApproval ritira una richiesta di approvazione in attesa, con una motivazione.
// Possono farlo chi l'ha chiesta, il demand manager e il PMO della richiesta, chi amministra l'organizzazione e, per budget e trasferimenti, chi gestisce la finanza.
func (s *Server) withdrawApproval(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.Approvals.Withdraw(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// remindApproval risponde con i nomi di chi ha ricevuto il sollecito («mandato a …»).
func (s *Server) remindApproval(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var to []string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) (err error) {
		to, err = s.Approvals.RemindWho(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if to == nil {
		to = []string{}
	}
	shared.WriteJSON(w, http.StatusOK, remindResponse{to})
}

// reassignStep sposta un passo di approvazione aperto su una persona precisa, con una motivazione.
func (s *Server) reassignStep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
		Reason   string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.Approvals.Reassign(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.MemberID, in.Reason)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// recomputeSigners ricalcola il livello di chi firma un passo di ruolo aperto dopo una riorganizzazione.
func (s *Server) recomputeSigners(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.Approvals.RecomputeSigners(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
