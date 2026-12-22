package configuration

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Responsabili della configurazione (docs/development/config-owners.md).
//
//	GET    /api/v1/config-owners?area=&kind=&key=   chi è responsabile (nomi: lo può leggere chiunque sia nell'organizzazione)
//	GET    /api/v1/config-owners/objects?area=       oggetti a cui assegnare un responsabile (tenant.admin)
//	POST   /api/v1/config-owners                     assegna un gruppo o una persona (tenant.admin)
//	DELETE /api/v1/config-owners/{id}                revoca (tenant.admin)
//	GET    /api/v1/me/config                         cosa gestisce chi guarda (aree e oggetti)
func (s *Server) configOwnerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/config-owners", shared.InTenant(shared.InternalOnly(s.listConfigOwners)))
	mux.HandleFunc("GET /api/v1/config-owners/objects", shared.InTenant(s.configObjects))
	mux.HandleFunc("POST /api/v1/config-owners", shared.InTenant(s.addConfigOwner))
	mux.HandleFunc("DELETE /api/v1/config-owners/{id}", shared.InTenant(s.removeConfigOwner))
	mux.HandleFunc("GET /api/v1/me/config", shared.InTenant(s.myConfig))
}

// listConfigOwners elenca i responsabili di configurazione di un'area o di un oggetto (`area`, `kind`, `key`), compresi i responsabili impliciti dei team valutatori per modelli e tipi di valutazione. Solo per utenti interni.
func (s *Server) listConfigOwners(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := engine.ListConfigOwners(r.Context(), tx, engine.ConfigOwnerFilter{Area: q.Get("area"), Kind: q.Get("kind"), Key: q.Get("key")})
		return itemsOut[engine.ConfigOwner]{Items: items}, err
	})
}

// configObjects elenca gli oggetti di un'area a cui si può assegnare un responsabile. Solo per `tenant.admin`.
func (s *Server) configObjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !p.Can("tenant.admin") {
			return nil, engine.ErrForbidden
		}
		items, err := engine.ConfigObjects(r.Context(), tx, r.URL.Query().Get("area"))
		return itemsOut[engine.ConfigObject]{Items: items}, err
	})
}

// addConfigOwner dà a una persona, a un gruppo o a un'unità l'incarico di gestore di un'area o di un oggetto di configurazione. Solo per `tenant.admin`.
func (s *Server) addConfigOwner(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.ConfigOwnerInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.ConfigOwner, error) {
		return engine.AddConfigOwner(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// removeConfigOwner toglie un incarico di gestore di configurazione; resta nella storia, revocato. Solo per `tenant.admin`.
func (s *Server) removeConfigOwner(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, engine.RemoveConfigOwner(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// myConfig dice quali aree e quali oggetti di configurazione gestisce chi chiama.
func (s *Server) myConfig(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.ConfigMine, error) {
		return engine.ConfigOf(r.Context(), tx, shared.ActorOf(r, p))
	})
}
