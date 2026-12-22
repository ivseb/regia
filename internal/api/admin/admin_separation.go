package admin

import (
	"net/http"

	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

// Separazione dei compiti sui ruoli (internal/platform/admin/separation.go): la regola
// dell'organizzazione e le coppie di ruoli incompatibili.
func (s *Server) separationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/role-separation", shared.AdminOnly(s.adminSeparation))
	mux.HandleFunc("PUT /api/v1/admin/role-separation", shared.AdminSession(s.adminSetSeparationMode))
	mux.HandleFunc("PUT /api/v1/admin/roles/{id}/incompatible", shared.AdminSession(s.adminSetIncompatible))
}

// adminSeparation restituisce la configurazione della separazione dei ruoli (modalità e ruoli incompatibili).
func (s *Server) adminSeparation(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	v, err := s.Administration.Admin.Separation(r.Context(), p.TenantID)
	if err != nil {
		s.AdminError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, v)
}

// adminSetSeparationMode imposta la modalità di separazione dei ruoli.
func (s *Server) adminSetSeparationMode(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Mode string `json:"mode"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.SetSeparationMode(r.Context(), shared.AdminActor(r, p), in.Mode); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminSetIncompatible imposta l'elenco dei ruoli incompatibili con un ruolo, sostituendo il precedente.
func (s *Server) adminSetIncompatible(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		RoleIDs []string `json:"role_ids"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if err := s.Administration.Admin.SetRoleIncompatible(r.Context(), shared.AdminActor(r, p), r.PathValue("id"), in.RoleIDs); err != nil {
		s.AdminError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
