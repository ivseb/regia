package config

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/internal/risksql"
)

// ---------------------------------------------------------------------------
// Schemi di classificazione degli incidenti

// Criterion è un criterio di uno schema: una condizione sui fatti dell'incidente.
type Criterion struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Condition string `json:"condition"`
	// Primary: criterio principale (non conta tra i secondari).
	Primary bool   `json:"primary,omitempty"`
	Help    string `json:"help,omitempty"`
}

// Due è un termine di una tappa: tante ore o giorni da un momento dell'incidente.
type Due struct {
	From  string `json:"from"` // detected | classified | stage:<chiave>
	Hours int    `json:"hours,omitempty"`
	Days  int    `json:"days,omitempty"`
}

// Duration è il termine espresso come durata, per sommarlo a un istante.
func (d Due) Duration() time.Duration {
	return time.Duration(d.Hours)*time.Hour + time.Duration(d.Days)*24*time.Hour
}

// Stage è una tappa di notifica: la scadenza è il primo dei suoi termini.
type Stage struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Due  []Due  `json:"due"`
	Hint string `json:"hint,omitempty"`
}

// Scheme è uno schema di classificazione normativa (es. DORA, NIS2).
type Scheme struct {
	ID          string      `json:"id,omitempty"`
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	OutcomeName string      `json:"outcome_name"`
	Reference   string      `json:"reference,omitempty"`
	Description string      `json:"description,omitempty"`
	Active      bool        `json:"active"`
	Ordinal     int         `json:"ordinal"`
	Criteria    []Criterion `json:"criteria"`
	When        string      `json:"when"`
	Stages      []Stage     `json:"stages"`
}

type schemeDef struct {
	Criteria []Criterion `json:"criteria"`
	When     string      `json:"when"`
	Stages   []Stage     `json:"stages"`
}

// validateCriteria normalizza e controlla i criteri: chiavi uniche, nome e condizione analizzabile.
func (sc *Scheme) validateCriteria() error {
	seen := map[string]bool{}
	for i := range sc.Criteria {
		c := &sc.Criteria[i]
		c.Name, c.Condition, c.Help = strings.TrimSpace(c.Name), strings.TrimSpace(c.Condition), strings.TrimSpace(c.Help)
		if !keyRe.MatchString(c.Key) || seen[c.Key] {
			return engine.InvalidValue("criteria", "chiave del criterio %q non valida o ripetuta", c.Key)
		}
		seen[c.Key] = true
		if c.Name == "" || c.Condition == "" {
			return engine.InvalidParams("validation.risk.criterion_incomplete", "criteria", map[string]any{"key": c.Key}, "il criterio %s vuole un nome e una condizione", c.Key)
		}
		if _, err := engine.ParseCondition(c.Condition); err != nil {
			return engine.InvalidParams("validation.risk.criterion_error", "criteria", map[string]any{"key": c.Key, "detail": err.Error()}, "criterio %s: %v", c.Key, err)
		}
	}
	return nil
}

// Validate controlla lo schema: chiavi, condizioni analizzabili, termini delle tappe che
// rimandano a momenti o a tappe precedenti.
func (sc *Scheme) Validate() error {
	sc.Name, sc.OutcomeName = strings.TrimSpace(sc.Name), strings.TrimSpace(sc.OutcomeName)
	sc.Reference, sc.Description = strings.TrimSpace(sc.Reference), strings.TrimSpace(sc.Description)
	if !keyRe.MatchString(sc.Key) {
		return engine.InvalidValue("key", "chiave dello schema non valida")
	}
	if sc.Name == "" || len(sc.Name) > 120 || sc.OutcomeName == "" || len(sc.OutcomeName) > 60 {
		return engine.TooLong("name", 120, "nome dello schema (massimo 120 caratteri) ed esito (massimo 60) obbligatori")
	}
	if len(sc.Reference) > 500 || len(sc.Description) > 4000 {
		return engine.InvalidCode("validation.risk.reference_too_long", "reference", "riferimento o descrizione troppo lunghi")
	}
	if len(sc.Criteria) == 0 || len(sc.Criteria) > 30 {
		return engine.Required("criteria", "servono da 1 a 30 criteri")
	}
	if err := sc.validateCriteria(); err != nil {
		return err
	}
	sc.When = strings.TrimSpace(sc.When)
	if sc.When == "" {
		return engine.Required("when", "serve la regola dell'esito (es. criteria_met: >=1)")
	}
	if _, err := engine.ParseCondition(sc.When); err != nil {
		return engine.InvalidParams("validation.risk.outcome_rule_error", "when", map[string]any{"detail": err.Error()}, "regola dell'esito: %v", err)
	}
	if len(sc.Stages) > 10 {
		return engine.InvalidCode("validation.risk.stages_too_many", "stages", "al massimo 10 tappe di notifica")
	}
	return sc.validateStages()
}

// validateStages controlla le tappe di notifica e i termini che rimandano a momenti o a tappe precedenti.
func (sc *Scheme) validateStages() error {
	stageSeen := map[string]bool{}
	for i := range sc.Stages {
		st := &sc.Stages[i]
		st.Name, st.Hint = strings.TrimSpace(st.Name), strings.TrimSpace(st.Hint)
		if !keyRe.MatchString(st.Key) || stageSeen[st.Key] {
			return engine.InvalidValue("stages", "chiave della tappa %q non valida o ripetuta", st.Key)
		}
		if st.Name == "" || len(st.Name) > 120 || len(st.Hint) > 2000 {
			return engine.TooLong("stages", 120, "la tappa %s vuole un nome (massimo 120 caratteri)", st.Key)
		}
		if len(st.Due) == 0 || len(st.Due) > 4 {
			return engine.InvalidParams("validation.risk.stage_terms_count", "stages", map[string]any{"key": st.Key}, "la tappa %s vuole da 1 a 4 termini", st.Key)
		}
		for _, d := range st.Due {
			ref, isStage := strings.CutPrefix(d.From, "stage:")
			switch {
			case d.From == "detected" || d.From == "classified":
			case isStage && stageSeen[ref]:
			default:
				return engine.InvalidParams("validation.risk.stage_term_from", "stages", map[string]any{"key": st.Key, "from": d.From}, "tappa %s: il termine parte da detected, classified o stage:<tappa precedente> (non %q)", st.Key, d.From)
			}
			if d.Hours < 0 || d.Days < 0 || d.Duration() <= 0 || d.Duration() > 400*24*time.Hour {
				return engine.InvalidParams("validation.risk.stage_term_duration", "stages", map[string]any{"key": st.Key}, "tappa %s: termine in ore o giorni, positivo e al massimo 400 giorni", st.Key)
			}
		}
		stageSeen[st.Key] = true
	}
	return nil
}

// Schemes elenca gli schemi del tenant (anche quelli non attivi).
func (s *Service) Schemes(ctx context.Context, tx pgx.Tx, onlyActive bool) ([]Scheme, error) {
	rows, err := risksql.New(tx).Schemes(ctx, onlyActive)
	if err != nil {
		return nil, err
	}
	out := make([]Scheme, 0, len(rows))
	for _, r := range rows {
		sc := Scheme{ID: r.ID, Key: r.Key, Name: r.Name, OutcomeName: r.OutcomeName, Reference: r.Reference, Description: r.Description,
			Active: r.Active, Ordinal: int(r.Ordinal)}
		var d schemeDef
		if err := json.Unmarshal(r.Definition, &d); err != nil {
			return nil, err
		}
		sc.Criteria, sc.When, sc.Stages = d.Criteria, d.When, d.Stages
		if sc.Stages == nil {
			sc.Stages = []Stage{}
		}
		out = append(out, sc)
	}
	return out, nil
}

// CanConfigureSchemes dice se chi agisce può modificare gli schemi di classificazione.
func CanConfigureSchemes(actor engine.Actor) bool {
	return actor.Has(core.PermAdmin) || actor.Has(core.PermIncident)
}

// SaveScheme crea o sostituisce lo schema con la chiave indicata (risk.admin o
// incident.manage). Le notifiche già generate non cambiano: le scadenze nuove valgono per le
// classificazioni successive.
func (s *Service) SaveScheme(ctx context.Context, tx pgx.Tx, actor engine.Actor, sc Scheme) (*Scheme, error) {
	if !CanConfigureSchemes(actor) {
		return nil, engine.ErrForbidden
	}
	if err := sc.Validate(); err != nil {
		return nil, err
	}
	def, _ := json.Marshal(schemeDef{Criteria: sc.Criteria, When: sc.When, Stages: sc.Stages})
	id, err := upsertScheme(ctx, tx, actor, sc, def)
	if err != nil {
		return nil, err
	}
	if err := core.AuditedValue(ctx, tx, actor, "incident_scheme.save", "incident_scheme", id, core.SchemeSaved{Key: sc.Key,
		Criteria: len(sc.Criteria), Stages: len(sc.Stages), Active: sc.Active}); err != nil {
		return nil, err
	}
	sc.ID = id
	return &sc, nil
}
