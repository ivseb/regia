package processes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) listProcesses(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out []engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.ListProcesses(r.Context(), tx, shared.ActorOf(r, p))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"items": out, "checks": s.Engine.GuardNames(), "actions": s.Engine.ActionKinds()})
}

func (s *Server) getProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out *engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.GetProcess(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) getProcessVersion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || n < 1 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid", "numero di versione non valido")
		return
	}
	var out *engine.Workflow
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.VersionDefinition(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) createProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.ProcessInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.CreateProcess(r.Context(), tx, shared.ActorOf(r, p), in, nil)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusCreated, out)
}

func (s *Server) updateProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.ProcessInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.UpdateProcess(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) saveDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Definition json.RawMessage `json:"definition"`
		Notes      string          `json:"notes"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ProcessInfo
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.SaveDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Definition, in.Notes)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) discardDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.Engine.DiscardDraft(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) publishProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var body configurationhttp.PublishBody
	if !shared.DecodeJSON(w, r, &body) {
		return
	}
	in, err := body.Input()
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	_ = in
	// Una bozza con passi di approvazione, se chi pubblica non amministra, va ai quattro occhi.
	(&configurationhttp.Server{State: s.State}).SubmitJSON(w, r, p, configurationhttp.VProcessPublish, r.PathValue("ref"), body, http.StatusOK)
}

func (s *Server) exportProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, _ := strconv.Atoi(r.URL.Query().Get("version"))
	var out *engine.Bundle
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.Export(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-v%d.json"`, out.Key, out.Version))
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}

func (s *Server) importProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var raw json.RawMessage
	if !shared.DecodeJSON(w, r, &raw) {
		return
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	publish := r.URL.Query().Get("publish") == "true"
	var out *engine.ProcessInfo
	var problems []engine.Problem
	err = s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, problems, err = s.Engine.Import(r.Context(), tx, shared.ActorOf(r, p), b, publish)
		return err
	})
	if err != nil {
		(&configurationhttp.Server{State: s.State}).ProblemsError(w, r, err, problems)
		return
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"process": out, "problems": problems})
}

func (s *Server) previewMigration(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.MigrationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.MigrationPlan
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.PreviewMigration(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) migrateProcess(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.MigrationInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.MigrationPlan
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.Migrate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) checkCondition(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Condition string `json:"condition"`
		Element   string `json:"element"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.ConditionCheck
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.CheckCondition(r.Context(), tx, shared.ActorOf(r, p), in.Condition, in.Element)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}
