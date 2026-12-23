package processes

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// processMeta restituisce i dati di riferimento per l'editor di un processo.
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

// processCatalog elenca i tipi di elemento e i pacchetti di partenza registrati dai moduli per creare processi.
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

// checkDefinition valida una definizione di processo senza salvarla, con gli stessi controlli della pubblicazione, e restituisce i problemi trovati.
// È una lettura fatta con POST: non cambia nulla.
func (s *Server) checkDefinition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in checkDefinitionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	// È una lettura fatta in POST: non si avvisano le pagine aperte (events.go).
	shared.Quiet(r)
	var out []engine.Problem
	var moving []engine.PhaseMove
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.CheckDefinition(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Definition, in.Changes)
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
	shared.WriteJSON(w, http.StatusOK, checkDefinitionResponse{Problems: out, Moving: moving})
}
