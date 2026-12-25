package auth

import (
	"net/http"

	"regia/internal/api/shared"
)

// Register collega al mux le rotte dell’area e i relativi controlli di accesso.
func Register(mux *http.ServeMux, state *shared.State) {
	s := &Server{state}
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	mux.HandleFunc("POST /api/v1/auth/logout", shared.Session(s.logout))
	mux.HandleFunc("GET /api/v1/me", shared.Authed(s.me))
	mux.HandleFunc("POST /api/v1/me/tenant", shared.Personal(s.switchTenant))
	mux.HandleFunc("GET /api/v1/auth/oidc/config", s.oidcConfig)
	mux.HandleFunc("GET /api/v1/auth/oidc/start", s.oidcStart)
	mux.HandleFunc("GET /api/v1/auth/oidc/test", shared.AdminSession(s.oidcTest))
	mux.HandleFunc("GET /api/v1/auth/oidc/callback", s.oidcCallback)
	mux.HandleFunc("GET /api/v1/me/account", shared.Authed(s.account))
	mux.HandleFunc("GET /api/v1/me/tokens", shared.SessionTenant(s.listTokens))
	mux.HandleFunc("POST /api/v1/me/tokens", shared.PersonalTenant(s.createToken))
	mux.HandleFunc("DELETE /api/v1/me/tokens/{id}", shared.PersonalTenant(s.revokeToken))
	s.moduleRoutes(mux)
}
