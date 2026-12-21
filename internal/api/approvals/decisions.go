package approvals

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine/approval"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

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
	shared.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Decision   string `json:"decision"`
		Comment    string `json:"comment"`
		Conditions string `json:"conditions"`
		// Le condizioni una per una, con responsabile e scadenza.
		ConditionItems []approval.ConditionInput `json:"condition_items"`
	}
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
