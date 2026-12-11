package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Responsabili della configurazione (docs/sviluppo/responsabili-configurazione.md).
//
//	GET    /api/v1/config-owners?area=&kind=&key=   chi è responsabile (nomi: lo può leggere chiunque sia nell'organizzazione)
//	GET    /api/v1/config-owners/objects?area=       oggetti a cui assegnare un responsabile (tenant.admin)
//	POST   /api/v1/config-owners                     assegna un gruppo o una persona (tenant.admin)
//	DELETE /api/v1/config-owners/{id}                revoca (tenant.admin)
//	GET    /api/v1/me/config                         cosa gestisce chi guarda (aree e oggetti)
func (s *Server) configOwnerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/config-owners", inTenant(internalOnly(s.listConfigOwners)))
	mux.HandleFunc("GET /api/v1/config-owners/objects", inTenant(s.configObjects))
	mux.HandleFunc("POST /api/v1/config-owners", inTenant(s.addConfigOwner))
	mux.HandleFunc("DELETE /api/v1/config-owners/{id}", inTenant(s.removeConfigOwner))
	mux.HandleFunc("GET /api/v1/me/config", inTenant(s.myConfig))
}

func (s *Server) listConfigOwners(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := engine.ListConfigOwners(r.Context(), tx, engine.ConfigOwnerFilter{Area: q.Get("area"), Kind: q.Get("kind"), Key: q.Get("key")})
		return map[string]any{"items": items}, err
	})
}

func (s *Server) configObjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !p.Can("tenant.admin") {
			return nil, engine.ErrForbidden
		}
		items, err := engine.ConfigObjects(r.Context(), tx, r.URL.Query().Get("area"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) addConfigOwner(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.ConfigOwnerInput
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.ConfigOwner, error) {
		return engine.AddConfigOwner(r.Context(), tx, actorOf(r, p), in)
	})
}

func (s *Server) removeConfigOwner(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, engine.RemoveConfigOwner(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) myConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.ConfigMine, error) {
		return engine.ConfigOf(r.Context(), tx, actorOf(r, p))
	})
}
