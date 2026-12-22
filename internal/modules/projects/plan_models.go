package projects

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/audit"
)

// Modelli di piano configurabili (migrazione 0312): le fasi di partenza di un progetto. I quattro modelli di
// sempre (Templates) sono di sistema e stanno nel codice (templatePhases); l'organizzazione aggiunge i suoi
// (plan_templates) con le fasi che vuole, per esempio quelle del suo SDLC a cascata.

var templateKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// TemplatePhase è una fase di un modello di piano.
type TemplatePhase struct {
	Name string `json:"name"`
	// Gate: il cancello di approvazione parte acceso.
	Gate bool `json:"gate"`
	// Build: la fase in cui vanno i work package nati dagli impatti della richiesta.
	Build bool `json:"build"`
	// When: la fase serve solo ai progetti che soddisfano la condizione («project_size: Grande»), come nel
	// piano documentale; vuota = sempre (conditional_stages.go).
	When string `json:"when,omitempty"`
}

// PlanTemplate è un modello di piano, di sistema o dell'organizzazione.
type PlanTemplate struct {
	Key         string          `json:"key"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Phases      []TemplatePhase `json:"phases"`
	System      bool            `json:"system"`
	Archived    bool            `json:"archived"`
}

var systemTemplateNames = map[string]string{"agile": "Agile", "waterfall": "A cascata", "mixed": "Misto", "contract": "A contratto"}

func systemTemplate(key string) PlanTemplate {
	t := PlanTemplate{Key: key, Name: systemTemplateNames[key], System: true, Phases: []TemplatePhase{}}
	for _, p := range templatePhases[key] {
		t.Phases = append(t.Phases, TemplatePhase{Name: p.name, Gate: p.gate, Build: p.build})
	}
	return t
}

// PlanTemplates elenca i modelli di piano: quelli di sistema, poi quelli dell'organizzazione.
func (s *Service) PlanTemplates(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]PlanTemplate, error) {
	// La configurazione non è lavoro di un'unità: la legge chi legge gli elementi anche solo di alcune unità.
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	return listPlanTemplates(ctx, tx)
}

func listPlanTemplates(ctx context.Context, tx pgx.Tx) ([]PlanTemplate, error) {
	out := []PlanTemplate{}
	for _, k := range Templates {
		out = append(out, systemTemplate(k))
	}
	rows, err := itemssql.New(tx).ListTemplates(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		t := PlanTemplate{Key: row.Key, Name: row.Name, Description: row.Description, Archived: row.Archived, Phases: []TemplatePhase{}}
		if err := json.Unmarshal(row.Phases, &t.Phases); err != nil {
			return out, err
		}
		out = append(out, t)
	}
	return out, nil
}

// SavePlanTemplate crea o modifica un modello dell'organizzazione (chi amministra il tenant). I modelli di
// sistema non si cambiano; un modello archiviato non si offre più per i progetti nuovi, ma quelli già creati
// con lui restano come sono.
func (s *Service) SavePlanTemplate(ctx context.Context, tx pgx.Tx, actor engine.Actor, in PlanTemplate) (*PlanTemplate, error) {
	if !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	in.Key = strings.TrimSpace(strings.ToLower(in.Key))
	if !templateKeyRe.MatchString(in.Key) {
		return nil, engine.InvalidCode("validation.projects.template_key", "key", "chiave del modello: minuscole, cifre e _, iniziando con una lettera")
	}
	if slices.Contains(Templates, in.Key) {
		return nil, engine.InvalidCode("validation.projects.template_system", "key", "i modelli di sistema non si cambiano: scegli un'altra chiave")
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, engine.Required("name", "il nome del modello è obbligatorio")
	}
	if len(in.Name) > 200 || len(in.Description) > 1000 {
		return nil, engine.TooLong("name", 200, "nome o descrizione troppo lunghi")
	}
	seen := map[string]bool{}
	for i := range in.Phases {
		n, err := phaseName(&in.Phases[i].Name)
		if err != nil {
			return nil, err
		}
		in.Phases[i].Name = n
		in.Phases[i].When = strings.TrimSpace(in.Phases[i].When)
		if w := in.Phases[i].When; w != "" {
			if _, err := engine.ParseCondition(w); err != nil {
				return nil, engine.InvalidParamPair("validation.projects.template_when", "phases", "phase", n, "error", err.Error(),
					"la condizione della fase «%s» non è valida: %v", n, err)
			}
		}
		if seen[strings.ToLower(n)] {
			return nil, engine.Duplicate("phases", "la fase «%s» c'è due volte", n)
		}
		seen[strings.ToLower(n)] = true
	}
	if in.Phases == nil {
		in.Phases = []TemplatePhase{}
	}
	raw, err := json.Marshal(in.Phases)
	if err != nil {
		return nil, err
	}
	if err := itemssql.New(tx).SaveTemplate(ctx, itemssql.SaveTemplateParams{
		Key: in.Key, Name: in.Name, Description: strings.TrimSpace(in.Description), Phases: raw, Archived: in.Archived,
	}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "projects.plan_template", EntityType: "plan_template",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		templateSaved{Key: in.Key, Phases: len(in.Phases), Archived: in.Archived}); err != nil {
		return nil, err
	}
	in.System = false
	return &in, nil
}

// phasesFor restituisce le fasi di partenza del modello (di sistema o dell'organizzazione).
func phasesFor(ctx context.Context, tx pgx.Tx, key string) ([]phaseTpl, error) {
	if slices.Contains(Templates, key) {
		return templatePhases[key], nil
	}
	raw, err := itemssql.New(tx).TemplatePhases(ctx, key)
	if err != nil {
		return nil, err
	}
	var list []TemplatePhase
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := make([]phaseTpl, 0, len(list))
	for _, p := range list {
		out = append(out, phaseTpl{name: p.Name, gate: p.Gate, build: p.Build, when: p.When})
	}
	return out, nil
}

// ValidTemplate dice se il modello esiste: di sistema o dell'organizzazione e non archiviato.
func ValidTemplate(ctx context.Context, tx pgx.Tx, key string) (bool, error) {
	if slices.Contains(Templates, key) {
		return true, nil
	}
	return itemssql.New(tx).HasTemplate(ctx, key)
}

// buildPhaseNamesOf: le fasi dei work package nati dagli impatti, secondo il modello del progetto; se il modello non
// ne indica nessuna vale l'elenco dei modelli di sistema.
func buildPhaseNamesOf(ctx context.Context, tx pgx.Tx, projectID string) ([]string, error) {
	tpl, err := itemssql.New(tx).ProjectTemplate(ctx, projectID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var out []string
	if tpl != "" {
		if phs, err := phasesFor(ctx, tx, tpl); err == nil {
			for _, p := range phs {
				if p.build {
					out = append(out, p.name)
				}
			}
		}
	}
	if len(out) == 0 {
		out = buildPhaseNames()
	}
	return out, nil
}

type templateSaved struct {
	Key      string `json:"key"`
	Phases   int    `json:"phases"`
	Archived bool   `json:"archived"`
}
