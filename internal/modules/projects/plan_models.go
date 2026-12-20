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
	rows, err := tx.Query(ctx, `select key, name, description, phases, archived from plan_templates order by lower(name), key`)
	if err != nil {
		return nil, err
	}
	custom, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PlanTemplate, error) {
		var t PlanTemplate
		var raw []byte
		if err := r.Scan(&t.Key, &t.Name, &t.Description, &raw, &t.Archived); err != nil {
			return t, err
		}
		t.Phases = []TemplatePhase{}
		return t, json.Unmarshal(raw, &t.Phases)
	})
	return append(out, custom...), err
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
				return nil, engine.InvalidParams("validation.projects.template_when", "phases", map[string]any{"phase": n, "error": err.Error()},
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
	if _, err := tx.Exec(ctx, `insert into plan_templates (tenant_id, key, name, description, phases, archived)
		values (app_tenant(), $1, $2, $3, $4, $5)
		on conflict (tenant_id, key) do update set name = excluded.name, description = excluded.description,
		  phases = excluded.phases, archived = excluded.archived`, in.Key, in.Name, strings.TrimSpace(in.Description), raw, in.Archived); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "projects.plan_template", EntityType: "plan_template",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"key": in.Key, "phases": len(in.Phases), "archived": in.Archived}}); err != nil {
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
	var raw []byte
	if err := tx.QueryRow(ctx, `select phases from plan_templates where key = $1 and not archived`, key).Scan(&raw); err != nil {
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
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from plan_templates where key = $1 and not archived)`, key).Scan(&ok)
	return ok, err
}

// buildPhaseNamesOf: le fasi dei work package nati dagli impatti, secondo il modello del progetto; se il modello non
// ne indica nessuna vale l'elenco dei modelli di sistema.
func buildPhaseNamesOf(ctx context.Context, tx pgx.Tx, projectID string) ([]string, error) {
	var tpl string
	if err := tx.QueryRow(ctx, `select template from ext_project where element_id = $1`, projectID).Scan(&tpl); err != nil && !errors.Is(err, pgx.ErrNoRows) {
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
