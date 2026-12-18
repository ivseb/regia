package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
)

// Entità del registro delle informazioni DORA, modelli delle notifiche (DORA, NIS2, volontarie) e
// notifiche volontarie (internal/modules/risk/entities.go e notice_templates.go). Le rotte si
// registrano in riskRoutes.

func (s *Server) riskEntityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/ict/entities", inTenant(s.listEntities))
	mux.HandleFunc("POST /api/v1/ict/entities", inTenant(s.createEntity))
	mux.HandleFunc("PATCH /api/v1/ict/entities/{id}", inTenant(s.updateEntity))
	mux.HandleFunc("DELETE /api/v1/ict/entities/{id}", inTenant(s.deleteEntity))
	mux.HandleFunc("GET /api/v1/regulations", inTenant(s.getRegulations))
	mux.HandleFunc("PUT /api/v1/regulations", inTenant(s.putRegulations))
	mux.HandleFunc("GET /api/v1/regulatory-notifications/{id}/template", inTenant(s.notificationTemplate))
	mux.HandleFunc("POST /api/v1/incidents/{ref}/voluntary-notifications", inTenant(s.createVoluntaryNotification))
}

func (s *Server) listEntities(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := actorOf(r, p)
		items, err := s.risk.Entities(r.Context(), tx, a)
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": items, "entity_types": risk.EntityTypes, "can_edit": a.Has(risk.PermAdmin)}, nil
	})
}

func (s *Server) createEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.EntityInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.Entity, error) {
		return s.risk.SaveEntity(r.Context(), tx, actorOf(r, p), "", in)
	})
}

func (s *Server) updateEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.EntityInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Entity, error) {
		return s.risk.SaveEntity(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deleteEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.risk.DeleteEntity(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) notificationTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.NoticePrefill, error) {
		return s.risk.PrefillNotice(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) createVoluntaryNotification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Kind string `json:"kind"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.risk.CreateVoluntary(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Kind)
	})
}

// Norme a cui è soggetta l'organizzazione (internal/modules/risk/regulations.go).
func (s *Server) getRegulations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.Norme, error) {
		return s.risk.Norme(r.Context(), tx, actorOf(r, p))
	})
}

func (s *Server) putRegulations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Dora bool `json:"dora"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Norme, error) {
		return s.risk.RegulationSet(r.Context(), tx, actorOf(r, p), in.Dora)
	})
}
