package elements

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Collegamenti dalla scheda di un elemento (engine/item_links.go): si aggiungono e si tolgono
// da dove si leggono. Rispondono con l'elenco aggiornato dei collegamenti.
func (s *Server) linksRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/elements/{ref}/links", shared.InTenant(s.addElementLink))
	mux.HandleFunc("DELETE /api/v1/elements/{ref}/links/{relation_id}", shared.InTenant(s.removeElementLink))
}

// addElementLink collega l'elemento a un altro con un tipo di relazione e un verso, e restituisce i collegamenti aggiornati.
// Serve poter scrivere l'elemento e leggere quello collegato; vale anche su un elemento chiuso.
func (s *Server) addElementLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in addLinkRequest
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Links, error) {
		return s.Engine.AddLink(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Type, in.Direction, in.Target)
	})
}

// removeElementLink toglie un collegamento (`relation_id`) dell'elemento e restituisce i collegamenti aggiornati.
func (s *Server) removeElementLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Links, error) {
		return s.Engine.RemoveLink(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("relation_id"))
	})
}
