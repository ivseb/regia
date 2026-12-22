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

// listEntities elenca le entità del registro delle informazioni ICT, con i tipi ammessi e se la persona le può modificare.
func (s *Server) listEntities(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		items, err := s.Risk.Entities(r.Context(), tx, a)
		if err != nil {
			return nil, err
		}
		return entityList{Items: items, EntityTypes: risk.EntityTypes, CanEdit: a.Has(risk.PermAdmin)}, nil
	})
}

// createEntity crea un'entità del registro delle informazioni ICT.
func (s *Server) createEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.EntityInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.Entity, error) {
		return s.Risk.SaveEntity(r.Context(), tx, shared.ActorOf(r, p), "", in)
	})
}

// updateEntity modifica un'entità del registro delle informazioni ICT.
func (s *Server) updateEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in risk.EntityInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Entity, error) {
		return s.Risk.SaveEntity(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deleteEntity elimina un'entità del registro delle informazioni ICT.
func (s *Server) deleteEntity(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Risk.DeleteEntity(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// notificationTemplate restituisce il modello della notifica con i campi già compilati dai dati dell'incidente.
func (s *Server) notificationTemplate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.NoticePrefill, error) {
		return s.Risk.PrefillNotice(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// createVoluntaryNotification crea una notifica volontaria per un incidente, del tipo indicato in `kind`.
func (s *Server) createVoluntaryNotification(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in voluntaryNotificationRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*risk.Notification, error) {
		return s.Risk.CreateVoluntary(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Kind)
	})
}

// Norme a cui è soggetta l'organizzazione (internal/modules/risk/core/regulations.go).
func (s *Server) getRegulations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*risk.Norme, error) {
		return s.Risk.Norme(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// putRegulations imposta le normative applicabili all'organizzazione (DORA sì/no).
func (s *Server) putRegulations(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in regulationsRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*risk.Norme, error) {
		return s.Risk.RegulationSet(r.Context(), tx, shared.ActorOf(r, p), in.Dora)
	})
}
