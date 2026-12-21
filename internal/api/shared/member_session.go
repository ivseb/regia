package shared

import (
	"net/http"

	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// SessionOnly richiede la sessione di un membro dell’organizzazione ed esclude token personali e accessi OAuth.
func (s *State) SessionOnly(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.MemberID == "" || p.TokenID != "" || p.AuthMethod == "oauth" {
			s.EngineError(w, r, engine.ErrForbidden)
			return
		}
		h(w, r, p)
	})
}
