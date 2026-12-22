package elements

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

func (s *Server) typesRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/types", shared.InTenant(s.listTypes))
	mux.HandleFunc("POST /api/v1/types", shared.InTenant(s.createType))
	mux.HandleFunc("PATCH /api/v1/types/{key}", shared.InTenant(s.updateType))
	mux.HandleFunc("GET /api/v1/type-names", shared.InTenant(s.typeNames))
	mux.HandleFunc("GET /api/v1/state-labels", shared.InTenant(s.stateLabels))
}

// listTypes elenca i tipi di elemento dell'organizzazione, anche archiviati, con i contatori e i moduli creabili.
// Serve il permesso di amministrare i tipi.
func (s *Server) listTypes(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (typeListResponse, error) {
		items, err := s.Engine.ListTypeConfigs(r.Context(), tx, shared.ActorOf(r, p))
		return typeListResponse{Items: items, CreatableModules: engine.CreatableModules}, err
	})
}

// createType crea un tipo di elemento non di sistema; con `from` copia fasi, campi e spazi da un modello.
// Serve il permesso di amministrare i tipi.
func (s *Server) createType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.TypeCreate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.TypeConfig, error) {
		return s.Engine.CreateType(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// updateType modifica un tipo di elemento.
func (s *Server) updateType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.TypeUpdate
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.TypeConfig, error) {
		return s.Engine.UpdateType(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
	})
}

// typeNames elenca nomi, plurali, icone e colori dei tipi, senza richiedere permessi di amministrazione.
// Con `lang` i nomi sono nella lingua indicata, se esistono.
func (s *Server) typeNames(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (typeNamesResponse, error) {
		items, err := engine.TypeNames(r.Context(), tx, r.URL.Query().Get("lang"))
		return typeNamesResponse{Items: items}, err
	})
}

// stateLabels: i nomi per lingua delle fasi (nome → lingua → etichetta), per mostrare lo stato nelle liste.
func (s *Server) stateLabels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (stateLabelsResponse, error) {
		items, err := engine.StateLabels(r.Context(), tx)
		return stateLabelsResponse{Items: items}, err
	})
}
