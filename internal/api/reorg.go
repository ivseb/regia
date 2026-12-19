package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/reorg"
	"regia/internal/platform/auth"
)

func (s *Server) reorgRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/org/reorgs", inTenant(s.listReorgs))
	mux.HandleFunc("POST /api/v1/org/reorgs", inTenant(s.createReorg))
	mux.HandleFunc("PUT /api/v1/org/reorgs/{id}", inTenant(s.updateReorg))
	mux.HandleFunc("GET /api/v1/org/reorgs/{id}/preview", inTenant(s.previewReorg))
	mux.HandleFunc("POST /api/v1/org/reorgs/{id}/schedule", inTenant(s.scheduleReorg))
	mux.HandleFunc("POST /api/v1/org/reorgs/{id}/cancel", inTenant(s.cancelReorg))
	mux.HandleFunc("GET /api/v1/elements/{id}/viewers-at", inTenant(s.elementViewersAt))
}

func (s *Server) listReorgs(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (map[string]any, error) {
		items, err := reorg.List(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) createReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.saveReorg(w, r, p, "", http.StatusCreated)
}

func (s *Server) updateReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.saveReorg(w, r, p, r.PathValue("id"), http.StatusOK)
}

func (s *Server) saveReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal, id string, status int) {
	var in reorg.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, status, func(tx pgx.Tx) (map[string]string, error) {
		id, err := reorg.Save(r.Context(), tx, actorOf(r, p), id, in)
		return map[string]string{"id": id}, err
	})
}

// L'anteprima applica gli spostamenti e li annulla: serve una transazione che scrive.
func (s *Server) previewReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*reorg.PreviewResult, error) {
		return reorg.Preview(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) scheduleReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (map[string]string, error) {
		st, err := reorg.Schedule(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		return map[string]string{"status": st}, err
	})
}

func (s *Server) cancelReorg(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, reorg.Cancel(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) elementViewersAt(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*reorg.History, error) {
		return reorg.WhoCouldSee(r.Context(), tx, actorOf(r, p), r.PathValue("id"), r.URL.Query().Get("at"))
	})
}
