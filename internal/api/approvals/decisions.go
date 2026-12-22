package approvals

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine/approval"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// inbox elenca i passi di approvazione che chi chiama può decidere, direttamente o per delega.
// Con `type=change` solo quelli dei cambiamenti.
func (s *Server) inbox(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var items []approval.InboxItem
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if r.URL.Query().Get("type") == "change" {
			items, err = s.Approvals.ChangeInbox(r.Context(), tx, shared.ActorOf(r, p))
		} else {
			items, err = s.Approvals.Inbox(r.Context(), tx, shared.ActorOf(r, p))
		}
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, inboxResponse{Items: items})
}

// decide registra la decisione di chi chiama su un passo di approvazione, con un commento e le eventuali condizioni.
// Se il passo chiude la richiesta, lo stato avanza.
func (s *Server) decide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in decideRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.Approvals.Decide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"),
			approval.DecideInput{Decision: in.Decision, Comment: in.Comment, Conditions: in.Conditions, ConditionItems: in.ConditionItems})
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
