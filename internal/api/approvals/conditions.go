package approvals

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// conditionFacts elenca i fatti che un tipo di elemento (`type`) offre alle condizioni, con un elemento d'esempio se esiste.
func (s *Server) conditionFacts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	typ := r.URL.Query().Get("type")
	var facts []engine.FactInfo
	var sample string
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		facts, sample, err = s.Engine.TypeFacts(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), typ)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if facts == nil {
		facts = []engine.FactInfo{}
	}
	shared.WriteJSON(w, http.StatusOK, conditionFactsResponse{facts, sample})
}

// countCondition dice su quanti elementi, tra quelli che chi chiama può leggere, una condizione è vera (di un tipo, o di tutti se vuoto).
// Una condizione vuota è vera per tutti; con una condizione non valida risponde con l'errore e non conta.
func (s *Server) countCondition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Condition string `json:"condition"`
		Type      string `json:"type"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ConditionCount
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.CountCondition(r.Context(), tx, shared.ActorOf(r, p), in.Condition, in.Type)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}
