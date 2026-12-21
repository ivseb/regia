package processes

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) previewRule(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Type      string `json:"type"`
		On        string `json:"on"`
		Condition string `json:"condition"`
		Days      int    `json:"days"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out *engine.RulePreview
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.PreviewRule(r.Context(), tx, shared.ActorOf(r, p), in.Type, in.On, in.Condition, in.Days)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) ruleRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	var out []engine.RuleRunItem
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = s.Engine.RuleRuns(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("rule"), limit)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if out == nil {
		out = []engine.RuleRunItem{}
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) automationSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var out engine.AutomationSettings
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if err := engine.RequireAnyConfigureArea(r.Context(), tx, shared.ActorOf(r, p), engine.AreaProcesses); err != nil {
			return err
		}
		var err error
		out, err = engine.GetAutomationSettings(r.Context(), tx)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) setAutomationSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.AutomationSettings
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	var out engine.AutomationSettings
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out, err = engine.SetAutomationSettings(r.Context(), tx, shared.ActorOf(r, p), in)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// automationRuns elenca le esecuzioni delle automazioni dell'organizzazione (registro, migrazione
// 0153), con i filtri della pagina: esito, processo, ultimi N giorni, pagina dopo un id.
func (s *Server) automationRuns(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	f := engine.AutomationRunFilter{Status: q.Get("status"), Process: q.Get("process")}
	f.Days, _ = strconv.Atoi(q.Get("days"))
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	f.Before, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	var items []engine.AutomationRun
	var more bool
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		items, more, err = s.Engine.AutomationRuns(r.Context(), tx, shared.ActorOf(r, p), f)
		return err
	})
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if items == nil {
		items = []engine.AutomationRun{}
	}
	shared.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "more": more})
}
