package shared

import (
	"errors"
	"net/http"

	"regia/internal/engine/notify"
	"regia/internal/engine/webhooks"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// adminState sono i servizi dell'amministrazione, creati da New con adminInit.
type adminState struct {
	Admin      *admin.Service    `json:"-"`
	Hooks      *webhooks.Service `json:"-"`
	InviteMail notify.Sender     `json:"-"`
	BaseURL    string            `json:"-"`
}

// AdminOnly: tenant.admin, per le letture (anche con un token API con quel permesso).
func AdminOnly(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Can(rbac.TenantAdmin, h)
}

// AdminSession: tenant.admin e una sessione con cookie, per ogni modifica di persone,
// accessi e integrazioni (un token API rubato non crea amministratori né link).
func AdminSession(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
	return Can(rbac.TenantAdmin, func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if p.TokenID != "" {
			WriteProblem(w, r, http.StatusForbidden, "auth.session_required", "operazione non consentita con un token API")
			return
		}
		h(w, r, p)
	})
}

// AdminActor associa alla richiesta amministrativa l’organizzazione, l’identità, la sessione e l’indirizzo del client.
func AdminActor(r *http.Request, p *auth.Principal) admin.Actor {
	return admin.Actor{TenantID: p.TenantID, AccountID: p.AccountID, MemberID: p.MemberID, SessionID: p.SessionID, IP: ClientIP(r)}
}

// AdminError traduce gli errori di amministrazione e webhook in risposte.
func (s *State) AdminError(w http.ResponseWriter, r *http.Request, err error) {
	var ae *admin.Error
	var we *webhooks.Error
	switch {
	case errors.As(err, &ae):
		problemFieldParams(w, r, ae.Status, ae.Code, ae.Msg, ae.Field, ae.Params)
	case errors.As(err, &we):
		ProblemField(w, r, we.Status, we.Code, we.Msg, we.Field)
	default:
		s.Internal(w, r, err)
	}
}
