package shared

import (
	"context"
	"errors"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/ai/tools"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
)

// AITools sono gli strumenti dell'AI con i servizi di questo server (anche per serve.go e il server MCP).
func (s *State) AITools() *tools.Services {
	return &tools.Services{DB: s.DB, Engine: s.Engine, Collab: s.Collab, Work: s.Work, Arch: s.Architecture, Projects: s.Projects}
}

// MCPPath è l'indirizzo del server MCP.
const MCPPath = "/api/v1/mcp"

// AiError traduce gli errori dell'AI; gli altri vanno al traduttore del motore.
func (s *State) AiError(w http.ResponseWriter, r *http.Request, err error) {
	var ae *ai.Error
	var pe *ai.ProviderError
	switch {
	case errors.As(err, &ae):
		problemFieldParams(w, r, ae.Status, ae.Code, ae.Msg, ae.Field, ae.Params)
	case errors.Is(err, context.DeadlineExceeded) && r.Context().Err() == nil:
		WriteProblem(w, r, http.StatusGatewayTimeout, "ai.timeout", "Il modello non ha risposto in tempo.")
	case errors.As(err, &pe):
		status, code := http.StatusBadGateway, "ai.provider_error"
		if ai.Down(err) {
			status, code = http.StatusServiceUnavailable, "ai.provider_down"
		}
		WriteProblemParams(w, r, status, code, pe.Error(), map[string]any{"reason": pe.Code})
	default:
		s.EngineError(w, r, err)
	}
}

// AiTx esegue l’operazione nell’organizzazione corrente e invia la risposta solo al termine della transazione.
func (s *State) AiTx(w http.ResponseWriter, r *http.Request, p *auth.Principal, readOnly bool, status int, fn func(tx pgx.Tx) (any, error)) {
	var out any
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: readOnly}, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	WriteJSON(w, status, out)
}

// MemberLang è la lingua della persona (per le risposte del modello).
func (s *State) MemberLang(r *http.Request, p *auth.Principal) string {
	lang := i18n.Default
	_ = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if l, err := i18n.CallerLang(r.Context(), tx, p.MemberID); err == nil {
			lang = l
		}
		return nil
	})
	return lang
}
