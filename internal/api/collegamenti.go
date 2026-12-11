package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Collegamenti dalla scheda di un elemento (engine/collegamenti.go): si aggiungono e si tolgono
// da dove si leggono. Rispondono con l'elenco aggiornato dei collegamenti.
func (s *Server) collegamentiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/elements/{ref}/links", inTenant(s.addElementLink))
	mux.HandleFunc("DELETE /api/v1/elements/{ref}/links/{relation_id}", inTenant(s.removeElementLink))
}

func (s *Server) addElementLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Type      string `json:"type"`
		Direction string `json:"direction"` // out | in
		Target    string `json:"target"`    // chiave o id
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Links, error) {
		return s.eng.AddLink(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Type, in.Direction, in.Target)
	})
}

func (s *Server) removeElementLink(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Links, error) {
		return s.eng.RemoveLink(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), r.PathValue("relation_id"))
	})
}
