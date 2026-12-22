package oauth

import (
	"errors"
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

func (s *Server) oauthMyGrants(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	items, err := s.Auth.ListOAuthGrants(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	mcpOn, oauthOn, err := s.Auth.TenantOAuthEnabled(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, oauthMyGrants{Items: items, Available: mcpOn && oauthOn && st.Enabled, McpURL: s.McpResource(r)})
}

func (s *Server) oauthRevokeGrant(w http.ResponseWriter, r *http.Request, p *auth.Principal, admin bool) {
	err := s.Auth.RevokeOAuthGrant(r.Context(), p, r.PathValue("id"), admin, shared.ClientIP(r))
	if errors.Is(err, auth.ErrOAuthNotFound) {
		shared.WriteProblem(w, r, http.StatusNotFound, "oauth.grant_not_found", "app collegata inesistente o già scollegata")
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) oauthRevokeMyGrant(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.oauthRevokeGrant(w, r, p, false)
}

func (s *Server) oauthTenantRevoke(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.oauthRevokeGrant(w, r, p, true)
}

func (s *Server) oauthTenantView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	mcpOn, oauthOn, err := s.Auth.TenantOAuthEnabled(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	grants, err := s.Auth.ListTenantOAuthGrants(r.Context(), p)
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, oauthTenantBody{Enabled: oauthOn, McpEnabled: mcpOn,
		Instance: oauthInstanceState{Enabled: st.Enabled, RegistrationEnabled: st.RegistrationEnabled}, Grants: grants})
}

func (s *Server) oauthTenantSet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Auth.SetTenantOAuth(r.Context(), p, in.Enabled, shared.ClientIP(r)); err != nil {
		s.Internal(w, r, err)
		return
	}
	s.oauthTenantView(w, r, p)
}

func (s *Server) oauthPlatformView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	st, err := s.Auth.OAuthSettings(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	clients, err := s.Auth.ListOAuthClients(r.Context())
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, oauthPlatformBody{Settings: st, Clients: clients, MaxClients: auth.MaxOAuthClients,
		Issuer: s.PublicBase(r), BaseURLSet: s.Administration.BaseURL != ""})
}

func (s *Server) oauthPlatformSet(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Enabled             bool `json:"enabled"`
		RegistrationEnabled bool `json:"registration_enabled"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if _, err := s.Auth.SetOAuthSettings(r.Context(), p, in.Enabled, in.RegistrationEnabled, shared.ClientIP(r)); err != nil {
		s.Internal(w, r, err)
		return
	}
	s.oauthPlatformView(w, r, p)
}

func (s *Server) oauthPlatformRevoke(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	err := s.Auth.RevokeOAuthClient(r.Context(), p, r.PathValue("id"), shared.ClientIP(r))
	if errors.Is(err, auth.ErrOAuthNotFound) {
		shared.WriteProblem(w, r, http.StatusNotFound, "oauth.client_not_found", "client inesistente o già revocato")
		return
	}
	if err != nil {
		s.Internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
