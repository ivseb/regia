package shared

import (
	"net/http"

	"regia/internal/platform/auth"
)

// Session richiede una sessione con cookie: gestire i token o cambiare tenant con un
// token permetterebbe a un token ridotto di crearne uno con più permessi.
func Session(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Authed(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TokenID != "" {
			WriteProblem(w, r, http.StatusForbidden, "auth.session_required", "operazione non consentita con un token API")
			return
		}
		h(w, r, p)
	})
}

// SessionTenant richiede una sessione con cookie e un tenant attivo.
func SessionTenant(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Session(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TenantID == "" {
			WriteProblem(w, r, http.StatusForbidden, "tenant.required", "nessun tenant attivo")
			return
		}
		h(w, r, p)
	})
}
