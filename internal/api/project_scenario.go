package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"regia/internal/ai"
	"regia/internal/engine"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// La simulazione di un ritardo è disponibile anche senza modello. Solo la
// richiesta esplicita di suggerimenti apre una chiamata al fornitore.
func (s *Server) projectScenario(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Scenario projects.ScenarioInput `json:"scenario"`
		Confirm  string                 `json:"confirm"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	ctx, actor, ref := r.Context(), actorOf(r, p), r.PathValue("ref")
	s.aiTx(w, r, p, in.Confirm == "", http.StatusOK, func(tx pgx.Tx) (any, error) {
		if in.Scenario.Move == "" {
			if _, _, err := s.ai.Resolve(ctx, tx, ai.FeaturePlan); err != nil {
				return nil, err
			}
		}
		if in.Confirm != "" {
			return s.proj.ApplyScenario(ctx, tx, actor, ref, in.Scenario, in.Confirm)
		}
		plan, err := s.proj.GetPlan(ctx, tx, actor, ref)
		if err != nil {
			return nil, err
		}
		return plan.Preview(in.Scenario)
	})
}

func (s *Server) suggestProjectPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Goal     string                 `json:"goal"`
		Scenario projects.ScenarioInput `json:"scenario"`
		Consent  bool                   `json:"consent"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if !in.Consent || utf8.RuneCountInString(in.Goal) > 2000 {
		s.engineError(w, r, engine.InvalidValue("goal", "controlla l’obiettivo e conferma l’invio al modello"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
	defer cancel()
	actor, ref := actorOf(r, p), r.PathValue("ref")
	var source []byte
	var projectID string
	delay := in.Scenario.Move != ""
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		plan, err := s.proj.GetPlan(ctx, tx, actor, ref)
		if err != nil {
			return err
		}
		if !plan.CanPlanScenario() {
			return engine.ErrForbidden
		}
		projectID = plan.Project.ID
		clip := func(v string, n int) string { u := []rune(v); return string(u[:min(n, len(u))]) }
		contextData := map[string]any{"modalita": "proposta", "ambito": "nuovi work package e milestone", "progetto": clip(plan.Project.Title, 300), "obiettivo": strings.TrimSpace(in.Goal), "scadenza": plan.Project.Target}
		v, doc, err := currentBrief(ctx, tx, projectID)
		if err != nil {
			return err
		}
		if doc != nil {
			contextData["versione"] = v
			contextData["sintesi"] = clip(doc.Summary, 2200)
			var requirements []string
			for _, row := range doc.Requirements[:min(18, len(doc.Requirements))] {
				requirements = append(requirements, clip(row.Text, 240))
			}
			contextData["requisiti"] = requirements
		} else {
			el, err := s.eng.Get(ctx, tx, actor, ref)
			if err != nil {
				return err
			}
			contextData["sintesi"] = clip(el.BodyText, 2200)
		}
		var existing []map[string]any
		found := in.Scenario.Parent == ""
		for _, it := range plan.Items {
			if it.Restricted || it.StateCategory == "cancelled" {
				continue
			}
			if it.ID == in.Scenario.Parent && it.StateCategory != "done" && it.Kind == projects.TypeWorkPackage && it.Mode != nil && *it.Mode == projects.ModeWaterfall {
				found = true
				contextData["ambito"] = "nuove attività e milestone per " + clip(it.Title, 200)
				contextData["capacita_giorni_settimana"] = it.Capacity
			}
			if len(existing) < 40 {
				existing = append(existing, map[string]any{"voce": clip(it.Title, 160), "tipo": it.Kind, "inizio": it.Start, "fine": it.End, "avanzamento": it.Progress})
			}
		}
		if !found {
			return engine.ErrForbidden
		}
		if in.Scenario.Phase != "" {
			name := ""
			for _, ph := range plan.Phases {
				if ph.ID == in.Scenario.Phase && ph.GateStatus != "approved" && ph.GateStatus != "pending" && !ph.Frozen && in.Scenario.Parent == "" {
					name = ph.Name
				}
			}
			if name == "" {
				return engine.ErrForbidden
			}
			contextData["fase"] = name
		}
		contextData["voci"] = existing
		if !delay {
			contextData["prima_data_utile"] = clip(in.Scenario.From, 10)
		}
		if delay {
			preview, err := plan.Preview(in.Scenario)
			if err != nil {
				return err
			}
			contextData["modalita"] = "ritardo"
			contextData["giorni"] = in.Scenario.Days
			contextData["effetti"] = preview.Lines[:min(24, len(preview.Lines))]
		}
		source, err = json.Marshal(contextData)
		return err
	})
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	result, err := s.ai.SuggestPlan(ctx, p.TenantID, actor, s.memberLang(r, p), projectID, string(source), delay)
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
