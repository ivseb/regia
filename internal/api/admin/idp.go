package admin

import (
	"net/http"

	scimhttp "regia/internal/api/scim"
	"regia/internal/api/shared"
	"regia/internal/platform/admin"
	"regia/internal/platform/auth"
)

func (s *Server) idpRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/admin/idp/preview", shared.AdminSession(s.adminPreviewGroups))
	mux.HandleFunc("GET /api/v1/admin/idp", shared.AdminOnly(s.adminIdP))
	mux.HandleFunc("GET /api/v1/admin/idp/test", shared.AdminOnly(s.adminLastGroupsTest))
	mux.HandleFunc("PUT /api/v1/admin/idp/settings", shared.AdminSession(s.adminSetIdP))
	mux.HandleFunc("POST /api/v1/admin/idp/groups", shared.AdminSession(s.adminCreateIdPGroup))
	mux.HandleFunc("DELETE /api/v1/admin/idp/groups/{id}", shared.AdminSession(s.adminDeleteIdPGroup))
	mux.HandleFunc("POST /api/v1/admin/idp/mappings", shared.AdminSession(s.adminCreateMapping))
	mux.HandleFunc("DELETE /api/v1/admin/idp/mappings/{id}", shared.AdminSession(s.adminDeleteMapping))
	mux.HandleFunc("POST /api/v1/admin/idp/scim-tokens", shared.AdminSession(s.adminCreateSCIMToken))
	mux.HandleFunc("DELETE /api/v1/admin/idp/scim-tokens/{id}", shared.AdminSession(s.adminRevokeSCIMToken))
	s.idpRuleRoutes(mux)
}

// adminIdP restituisce la configurazione dell'identity provider: impostazioni, gruppi esterni, token SCIM, indirizzo SCIM e stato dell'accesso OIDC.
func (s *Server) adminIdP(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out, err := s.Administration.Admin.IdP(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	base := s.Administration.BaseURL
	if base == "" {
		scheme := "https"
		if r.TLS == nil && s.Dev {
			scheme = "http"
		}
		base = scheme + "://" + r.Host
	}
	oidc := oidcInfo{Enabled: s.OIDC != nil}
	if s.OIDC != nil {
		oidc.Name = s.OIDC.Name()
	}
	shared.WriteJSON(w, http.StatusOK, idpResponse{
		Settings: out.Settings, Groups: out.Groups, SCIMTokens: out.SCIMTokens, SCIMActive: out.SCIMActive,
		SCIMBaseURL: base + scimhttp.ScimPrefix, OIDC: oidc,
		AllMembersRoles: out.AllMembersRoles, OnlyViewer: out.OnlyViewer,
	})
}

// adminSetIdP salva le impostazioni dell'identity provider.
func (s *Server) adminSetIdP(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in admin.IdPSettings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.SetIdPSettings(r.Context(), shared.AdminActor(r, p), in); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminCreateIdPGroup registra un gruppo dell'identity provider, con identificativo esterno e nome.
func (s *Server) adminCreateIdPGroup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		ExternalID  string `json:"external_id"`
		DisplayName string `json:"display_name"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.Administration.Admin.CreateIdPGroup(r.Context(), shared.AdminActor(r, p), in.ExternalID, in.DisplayName)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, createdID{ID: id})
}

// adminDeleteIdPGroup elimina un gruppo dell'identity provider registrato.
func (s *Server) adminDeleteIdPGroup(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.DeleteIdPGroup(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminCreateMapping collega un gruppo dell'identity provider a un gruppo dell'organizzazione.
func (s *Server) adminCreateMapping(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		IdPGroupID string `json:"idp_group_id"`
		GroupID    string `json:"group_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	id, err := s.Administration.Admin.CreateMapping(r.Context(), shared.AdminActor(r, p), in.IdPGroupID, in.GroupID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, createdID{ID: id})
}

// adminDeleteMapping elimina il collegamento tra un gruppo dell'identity provider e un gruppo dell'organizzazione.
func (s *Server) adminDeleteMapping(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.DeleteMapping(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminCreateSCIMToken crea un token SCIM e lo restituisce in chiaro, una sola volta.
// Il token non viene più mostrato dopo la creazione.
func (s *Server) adminCreateSCIMToken(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Name string `json:"name"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	secret, t, err := s.Administration.Admin.CreateSCIMToken(r.Context(), shared.AdminActor(r, p), in.Name)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	shared.WriteJSON(w, http.StatusCreated, scimTokenResponse{Token: secret, Item: t})
}

// adminRevokeSCIMToken revoca un token SCIM.
func (s *Server) adminRevokeSCIMToken(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if err := s.Administration.Admin.RevokeSCIMToken(r.Context(), shared.AdminActor(r, p), r.PathValue("id")); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminPreviewGroups mostra a quali gruppi finirebbe una persona con gli attributi indicati, senza salvare nulla.
func (s *Server) adminPreviewGroups(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in admin.GroupPreviewInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	out, err := s.Administration.Admin.PreviewGroups(r.Context(), p.TenantID, in)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	shared.WriteJSON(w, http.StatusOK, out)
}

// adminLastGroupsTest restituisce la prova dell'accesso aziendale fatta da chi chiama nell'ultima ora: i gruppi riconosciuti e gli altri campi che si potrebbero usare.
func (s *Server) adminLastGroupsTest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	out, err := s.Administration.Admin.LastGroupsTest(r.Context(), p.TenantID, p.MemberID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	shared.WriteJSON(w, http.StatusOK, groupsTestResponse{Test: out})
}
