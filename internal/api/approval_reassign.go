package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Riassegnazione di un passo di approvazione fermo (configurazione delegata, seconda ondata):
// chi amministra l'iter sposta un passo aperto su una persona precisa, con motivazione
// (approval.Service.Reassign, internal/engine/approval/riassegna.go).
func (s *Server) approvalReassignRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/approvals/steps/{id}/reassign", inTenant(s.reassignStep))
	// Ritiro e sollecito di una richiesta di approvazione (verifica di usabilità, B1 e G8):
	// approval.Service.Withdraw e Remind (internal/engine/approval/ritira.go, solleciti.go).
	mux.HandleFunc("POST /api/v1/approvals/requests/{id}/withdraw", inTenant(s.withdrawApproval))
	mux.HandleFunc("POST /api/v1/approvals/requests/{id}/remind", inTenant(s.remindApproval))
	// Approvazioni ferme: le richieste aperte degli iter che chi chiama amministra (approval/ferme.go).
	mux.HandleFunc("GET /api/v1/approvals/open", inTenant(s.openApprovals))
	s.approvalBudgetRoutes(mux) // righe del budget per chi decide (approvazioni_budget.go)
}

func (s *Server) openApprovals(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []approval.OpenItem
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) (err error) {
		items, err = s.approvals.Open(r.Context(), tx, actorOf(r, p))
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) withdrawApproval(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.approvals.Withdraw(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Reason)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// remindApproval risponde con i nomi di chi ha ricevuto il sollecito (L8: «mandato a …»).
func (s *Server) remindApproval(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var to []string
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) (err error) {
		to, err = s.approvals.RemindWho(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	if to == nil {
		to = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"to": to})
}

func (s *Server) reassignStep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
		Reason   string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.approvals.Reassign(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.MemberID, in.Reason)
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
