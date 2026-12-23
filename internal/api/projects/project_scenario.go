package projects

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/projects"
	"regia/internal/platform/auth"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

// La simulazione di un ritardo è disponibile anche senza modello. Solo la
// richiesta esplicita di suggerimenti apre una chiamata al fornitore.
func (s *Server) projectScenario(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in scenarioInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	ctx, actor, ref := r.Context(), shared.ActorOf(r, p), r.PathValue("ref")
	s.AiTx(w, r, p, in.Confirm == "", http.StatusOK, func(tx pgx.Tx) (any, error) {
		if in.Scenario.Move == "" {
			if _, _, err := s.Assistant.Resolve(ctx, tx, ai.FeaturePlan); err != nil {
				return nil, err
			}
		}
		if in.Confirm != "" {
			return s.Projects.ApplyScenario(ctx, tx, actor, ref, in.Scenario, in.Confirm)
		}
		plan, err := s.Projects.GetPlan(ctx, tx, actor, ref)
		if err != nil {
			return nil, err
		}
		return plan.Preview(in.Scenario)
	})
}

// suggestProjectPlan chiede al modello suggerimenti di work package e milestone per il piano del progetto, o per gestire un ritardo simulato. Serve poter pianificare scenari e il consenso esplicito all'invio al modello; l'obiettivo è al massimo di 2000 caratteri.
func (s *Server) suggestProjectPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in suggestionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if !in.Consent || utf8.RuneCountInString(in.Goal) > 2000 {
		s.EngineError(w, r, engine.InvalidValue("goal", "controlla l’obiettivo e conferma l’invio al modello"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.Assistant.TimeFor(r.Context(), p.TenantID, 100*time.Second))
	defer cancel()
	actor, ref := shared.ActorOf(r, p), r.PathValue("ref")
	var source []byte
	var projectID string
	delay := in.Scenario.Move != ""
	err := s.DB.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true, Member: actor.MemberID}, func(tx pgx.Tx) error {
		plan, err := s.Projects.GetPlan(ctx, tx, actor, ref)
		if err != nil {
			return err
		}
		if !plan.CanPlanScenario() {
			return engine.ErrForbidden
		}
		projectID = plan.Project.ID
		data, err := s.suggestionContext(ctx, tx, actor, ref, plan, in)
		if err != nil {
			return err
		}
		source, err = json.Marshal(data)
		return err
	})
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	result, err := s.Assistant.SuggestPlan(ctx, p.TenantID, actor, s.MemberLang(r, p), projectID, string(source), delay)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, result)
}

func (s *Server) suggestionContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, plan *projects.Plan, in suggestionInput) (*planContext, error) {
	data := &planContext{Mode: "proposal", Scope: "nuovi work package e milestone", Project: clip.Runes(plan.Project.Title, 300), Goal: strings.TrimSpace(in.Goal), Due: plan.Project.Target}
	if err := s.briefContext(ctx, tx, actor, ref, plan.Project.ID, data); err != nil {
		return nil, err
	}
	if !existingItems(plan, in.Scenario.Parent, data) {
		return nil, engine.ErrForbidden
	}
	if in.Scenario.Phase != "" {
		if data.Phase = openPhase(plan, in.Scenario.Phase, in.Scenario.Parent); data.Phase == "" {
			return nil, engine.ErrForbidden
		}
	}
	if in.Scenario.Move == "" {
		data.FirstAvailableDate = new(clip.Runes(in.Scenario.From, 10))
	} else {
		preview, err := plan.Preview(in.Scenario)
		if err != nil {
			return nil, err
		}
		data.Mode = "delay"
		data.Days = &in.Scenario.Days
		data.Effects = new(preview.Lines[:min(24, len(preview.Lines))])
	}
	return data, nil
}

// briefContext prende sintesi e requisiti dal brief corrente; senza brief vale il testo del progetto.
func (s *Server) briefContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, projectID string, data *planContext) error {
	v, doc, err := CurrentBrief(ctx, tx, projectID)
	if err != nil {
		return err
	}
	if doc == nil {
		el, err := s.Engine.Get(ctx, tx, actor, ref)
		if err != nil {
			return err
		}
		data.Summary = clip.Runes(el.BodyText, 2200)
		return nil
	}
	data.Version = &v
	data.Summary = clip.Runes(doc.Summary, 2200)
	var requirements []string
	for _, row := range doc.Requirements[:min(18, len(doc.Requirements))] {
		requirements = append(requirements, clip.Runes(row.Text, 240))
	}
	data.Requirements = &requirements
	return nil
}

// existingItems elenca le voci già a piano e dice se il work package scelto può riceverne di nuove:
// deve essere aperto e pianificato a cascata. Senza work package la proposta vale per il progetto.
func existingItems(plan *projects.Plan, parent string, data *planContext) bool {
	var existing []suggestedItem
	found := parent == ""
	for _, it := range plan.Items {
		if it.Restricted || it.StateCategory == "cancelled" {
			continue
		}
		if it.ID == parent && it.StateCategory != "done" && it.Kind == projects.TypeWorkPackage && it.Mode != nil && *it.Mode == projects.ModeWaterfall {
			found = true
			data.Scope = "nuove attività e milestone per " + clip.Runes(it.Title, 200)
			data.Capacity = &it.Capacity
		}
		if len(existing) < 40 {
			existing = append(existing, suggestedItem{Item: clip.Runes(it.Title, 160), Kind: it.Kind, Start: it.Start, End: it.End, Progress: it.Progress})
		}
	}
	data.Items = existing
	return found
}

// openPhase restituisce il nome della fase scelta se può ancora ricevere voci: non approvata, non in
// approvazione, non congelata, e solo per proposte a livello di progetto.
func openPhase(plan *projects.Plan, phase, parent string) string {
	name := ""
	for _, ph := range plan.Phases {
		if ph.ID == phase && ph.GateStatus != "approved" && ph.GateStatus != "pending" && !ph.Frozen && parent == "" {
			name = ph.Name
		}
	}
	return name
}
