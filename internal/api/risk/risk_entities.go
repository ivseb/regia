package risk

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
)

func (s *Server) riskEntityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/ict/entities", shared.InTenant(s.listEntities))
	mux.HandleFunc("POST /api/v1/ict/entities", shared.InTenant(s.createEntity))
	mux.HandleFunc("PATCH /api/v1/ict/entities/{id}", shared.InTenant(s.updateEntity))
	mux.HandleFunc("DELETE /api/v1/ict/entities/{id}", shared.InTenant(s.deleteEntity))
	mux.HandleFunc("GET /api/v1/regulations", shared.InTenant(s.getRegulations))
	mux.HandleFunc("PUT /api/v1/regulations", shared.InTenant(s.putRegulations))
	mux.HandleFunc("GET /api/v1/regulatory-notifications/{id}/template", shared.InTenant(s.notificationTemplate))
	mux.HandleFunc("POST /api/v1/incidents/{ref}/voluntary-notifications", shared.InTenant(s.createVoluntaryNotification))
}

func (s *Server) listEntities(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		items, err := s.Risk.Entities(r.Context(), tx, a)
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items, "entity_types": risk.EntityTypes, "can_edit": a.Has(risk.PermAdmin)}, nil
	})
}

func (s *Server) createEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.EntityInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.Entity, error) {
		return s.Risk.SaveEntity(r.Context(), tx, shared.ActorOf(r, p), "", in)
	})
}

func (s *Server) updateEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.EntityInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Entity, error) {
		return s.Risk.SaveEntity(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deleteEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Risk.DeleteEntity(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) notificationTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.NoticePrefill, error) {
		return s.Risk.PrefillNotice(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) createVoluntaryNotification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Kind string `json:"kind"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.Risk.CreateVoluntary(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Kind)
	})
}

// Norme a cui è soggetta l'organizzazione (internal/modules/risk/regulations.go).
func (s *Server) getRegulations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.Norme, error) {
		return s.Risk.Norme(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) putRegulations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Dora bool `json:"dora"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Norme, error) {
		return s.Risk.RegulationSet(r.Context(), tx, shared.ActorOf(r, p), in.Dora)
	})
}
