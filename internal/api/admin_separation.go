package api

import (
	"net/http"

	"regia/internal/platform/auth"
)

// Separazione dei compiti sui ruoli (internal/platform/admin/separation.go): la regola
// dell'organizzazione e le coppie di ruoli incompatibili.
func (s *Server) separationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/role-separation", adminOnly(s.adminSeparation))
	mux.HandleFunc("PUT /api/v1/admin/role-separation", adminSession(s.adminSetSeparationMode))
	mux.HandleFunc("PUT /api/v1/admin/roles/{id}/incompatible", adminSession(s.adminSetIncompatible))
}

func (s *Server) adminSeparation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	v, err := s.adm.admin.Separation(r.Context(), p.TenantID)
	if err != nil {
		s.adminError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) adminSetSeparationMode(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Mode string `json:"mode"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := s.adm.admin.SetSeparationMode(r.Context(), adminActor(r, p), in.Mode); err != nil {
		s.adminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminSetIncompatible(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		RoleIDs []string `json:"role_ids"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := s.adm.admin.SetRoleIncompatible(r.Context(), adminActor(r, p), r.PathValue("id"), in.RoleIDs); err != nil {
		s.adminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
