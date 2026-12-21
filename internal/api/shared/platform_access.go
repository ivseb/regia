package shared

import (
	"net/http"

	"regia/internal/platform/auth"
)

// PlatformAdmin richiede una sessione con cookie e il ruolo di superamministratore.
func (s *State) PlatformAdmin(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Session(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if !p.IsPlatformAdmin {
			s.Log.Warn("organizzazioni: accesso negato, non è superamministratore", "account", p.AccountID, "request_id", RequestID(r.Context()))
			WriteProblem(w, r, http.StatusForbidden, "platform.admin_required", "riservato al superamministratore dell'istanza")
			return
		}
		h(w, r, p)
	})
}
