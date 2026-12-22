package work

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
)

// Board per team: configurazione delle colonne (bozza, anteprima, pubblicazione) e modelli.
func (s *Server) workBoardTeamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/work/spaces/{key}/board/config", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.BoardConfig, error) {
			return s.Work.BoardConfigOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
		})
	}))
	mux.HandleFunc("PUT /api/v1/work/spaces/{key}/board/draft", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in work.BoardSettings
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.BoardConfig, error) {
			return s.Work.SaveDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
		})
	}))
	mux.HandleFunc("DELETE /api/v1/work/spaces/{key}/board/draft", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.BoardConfig, error) {
			return s.Work.DiscardDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
		})
	}))
	mux.HandleFunc("POST /api/v1/work/spaces/{key}/board/preview", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in work.PreviewInput
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.BoardPreview, error) {
			return s.Work.PreviewBoard(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"), in)
		})
	}))
	mux.HandleFunc("POST /api/v1/work/spaces/{key}/board/publish", shared.InTenant(func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.BoardConfig, error) {
			return s.Work.PublishDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("key"))
		})
	}))
}
