package auth

import (
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

// oidcTestPage è la pagina dell'accesso aziendale, dove chi amministra legge l'esito della prova.
const oidcTestPage = "/settings/access?tab=identity"

// oidcTest avvia la prova dell'accesso aziendale: stesso giro dell'accesso, ma alla fine Regia mostra i gruppi riconosciuti e non cambia la sessione.
func (s *Server) oidcTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.OIDC == nil {
		shared.WriteProblem(w, r, http.StatusNotFound, "auth.oidc_disabled", "accesso unico non configurato")
		return
	}
	st := oidcState{Next: oidcTestPage, Tenant: p.TenantID, Member: p.MemberID}
	s.oidcRedirect(w, r, st, func(code string) { s.oidcTestDone(w, r, st, nil, code) })
}

// oidcTestDone registra l'esito per chi ha avviato la prova e torna alla pagina dell'accesso aziendale.
func (s *Server) oidcTestDone(w http.ResponseWriter, r *http.Request, st oidcState, id *auth.Identity, problem string) {
	if err := s.Administration.Admin.SaveGroupsTest(r.Context(), st.Tenant, st.Member, id, problem); err != nil {
		s.Internal(w, r, err)
		return
	}
	http.Redirect(w, r, oidcTestPage, http.StatusSeeOther)
}
