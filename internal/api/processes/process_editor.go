package processes

import (
	"encoding/json"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) processMeta(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *engine.ProcessMeta
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.ProcessMeta(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) processCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *engine.ProcessCatalog
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.Catalog(shared.LangCtx(r.Context(), tx, p), tx, shared.ActorOf(r, p))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) checkDefinition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition json.RawMessage `json:"definition"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// È una lettura fatta in POST: non si avvisano le pagine aperte (events.go).
	shared.Quiet(r)
	var out []engine.Problem
	var moving []engine.PhaseMove
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.CheckDefinition(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Definition)
		if err != nil {
			return err
		}
		// Richieste ferme nelle fasi di cui la bozza cambia le uscite: alla pubblicazione passano alla versione nuova.
		moving, err = s.Engine.MovesOnPublish(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Definition)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"problems": out, "moving": moving})
}
