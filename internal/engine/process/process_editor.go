package process

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/fields"
	"regia/internal/engine/internal/processsql"
	"regia/internal/engine/visibility"
	"regia/internal/platform/i18n"
	"regia/internal/platform/modules"
	"regia/internal/platform/sqlval"
)

// assignRole è l'unico tipo di azione del motore (vedi runAction).
var assignRole = core.ActionSchema{
	Kind: "assign_role", Name: "Assegna un ruolo",
	Description: "Assegna un ruolo sull'elemento a un gruppo o a un membro.",
	Fields: []core.ActionField{
		{Key: "role", Name: "Ruolo", Kind: "role", Required: true},
		{Key: "group", Name: "Gruppo", Kind: "group"},
		{Key: "member", Name: "Membro", Kind: "member"},
		{Key: "replace", Name: "Sostituisce i titolari attuali", Kind: "bool",
			Help: "Se attivo, chi ha già il ruolo lo perde; altrimenti si aggiunge."},
	},
	OneOf: []string{"group", "member"},
}

// DescribeFacts dà nome, tipo e valori suggeriti ai fatti che un modulo fornisce per un
// tipo di elemento (vedi Facts). Servono all'editor anche quando non c'è ancora
// nessun elemento del tipo da cui ricavarli.
func (s *Service) DescribeFacts(typeKey string, facts ...core.FactInfo) {
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Facts == nil {
		r.Facts = map[string][]core.FactInfo{}
	}
	for _, f := range facts {
		f.Key = strings.ToLower(f.Key)
		if f.Source == "" {
			f.Source = "module"
		}
		if f.Kind == "" {
			f.Kind = "text"
		}
		r.Facts[typeKey] = append(r.Facts[typeKey], f)
	}
}

// InputFacts dice quali dati di un tipo scrive una persona: solo quelli si possono chiedere come
// obbligatori, gli altri li calcola il programma.
func (s *Service) InputFacts(typeKey string, keys ...string) {
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Inputs == nil {
		r.Inputs = map[string][]string{}
	}
	r.Inputs[typeKey] = append(r.Inputs[typeKey], keys...)
}

// InputFactsOf elenca i dati del tipo scritti dalle persone.
func (s *Service) InputFactsOf(typeKey string) []string {
	s.Editor.Mu.RLock()
	defer s.Editor.Mu.RUnlock()
	return slices.Clone(s.Editor.Inputs[typeKey])
}

// DescribeFactsModule descrive i fatti di FactsModule: valgono per i tipi del modulo che non
// hanno una descrizione propria (DescribeFacts).
func (s *Service) DescribeFactsModule(module string, facts ...core.FactInfo) {
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.ModFacts == nil {
		r.ModFacts = map[string][]core.FactInfo{}
	}
	for _, f := range facts {
		f.Key = strings.ToLower(f.Key)
		if f.Source == "" {
			f.Source = "module"
		}
		if f.Kind == "" {
			f.Kind = "text"
		}
		r.ModFacts[module] = append(r.ModFacts[module], f)
	}
}

// DescribeAction registra lo schema di un tipo di azione delle regole (per l'editor).
// Uno schema con lo stesso tipo sostituisce il precedente.
func (s *Service) DescribeAction(a core.ActionSchema) {
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	r.Actions = slices.DeleteFunc(r.Actions, func(x core.ActionSchema) bool { return x.Kind == a.Kind })
	r.Actions = append(r.Actions, a)
}

// ActionSchemas elenca i tipi di azione: assign_role e poi quelli registrati dai moduli.
func (s *Service) ActionSchemas() []core.ActionSchema {
	r := &s.Editor
	r.Mu.RLock()
	defer r.Mu.RUnlock()
	out := append([]core.ActionSchema{assignRole}, automation.AutomationSchemas...)
	described := map[string]bool{assignRole.Kind: true}
	for _, a := range automation.AutomationSchemas {
		described[a.Kind] = true
	}
	for _, a := range r.Actions {
		if !described[a.Kind] {
			described[a.Kind] = true
			out = append(out, a)
		}
	}
	// I tipi registrati da un modulo senza descrizione si modificano con il modulo generico.
	for k := range s.Hooks.Actions {
		if !described[k] {
			out = append(out, core.ActionSchema{Kind: k, Name: k, Fields: []core.ActionField{}})
		}
	}
	slices.SortStableFunc(out[1+len(automation.AutomationSchemas):], func(a, b core.ActionSchema) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Starter registra un pacchetto di partenza (formato di export) offerto alla creazione
// di un processo. I pacchetti sono inclusi nel binario: uno non valido è un errore di
// programmazione e ferma l'avvio.
func (s *Service) Starter(raw []byte) {
	b, err := ParseBundle(raw)
	if err != nil {
		panic("pacchetto di partenza non valido: " + err.Error())
	}
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	r.Starters = slices.DeleteFunc(r.Starters, func(x core.Bundle) bool { return x.Key == b.Key })
	r.Starters = append(r.Starters, *b)
}

// PolicyInfo è una politica di approvazione attiva, per fase.
type PolicyInfo struct {
	ID       string            `json:"id"` // per aprirla in «Chi approva»
	Name     string            `json:"name"`
	Stage    string            `json:"stage"`
	Type     string            `json:"type,omitempty"` // vuoto = vale per tutti i tipi
	Outcomes map[string]string `json:"outcomes"`       // approve | reject | defer → fase di arrivo
}

// ProcessMeta sono i dati di riferimento per l'editor di un processo.
type ProcessMeta struct {
	Type     visibility.NamedKey   `json:"type"`
	Module   string                `json:"module"`
	Roles    []visibility.NamedKey `json:"roles"`
	Groups   []visibility.NamedKey `json:"groups"` // key = id del gruppo; nelle regole si usa il nome
	Checks   []string              `json:"checks"`
	Policies []PolicyInfo          `json:"policies"`
	Facts    []core.FactInfo       `json:"facts"`
	Sample   string                `json:"sample,omitempty"` // elemento da cui vengono gli esempi
	Actions  []core.ActionSchema   `json:"actions"`
	// Automazioni (automation.go): campi del tipo (eventi «change:», azione set_field), date
	// (eventi «at:»), tipi e relazioni (create_linked), webhook (per nome), segnaposto dei modelli.
	Fields    []MetaField           `json:"fields"`
	Dates     []core.DateSource     `json:"dates"`
	Types     []visibility.NamedKey `json:"types"`
	Relations []visibility.NamedKey `json:"relations"`
	Webhooks  []string              `json:"webhooks"`
	Spaces    []visibility.NamedKey `json:"spaces"`
	Templates []string              `json:"templates"`
	// Meanings: che cosa può essere una fase di questo tipo per il programma (meaning.go); vuoto se il
	// tipo non ne usa.
	Meanings []core.MeaningInfo `json:"meanings"`
	// FixedPhases: le fasi che il programma cerca per nome, che non si rinominano e non si tolgono.
	FixedPhases []string `json:"fixed_phases"`
}

// MetaField è un campo del tipo per l'editor delle automazioni.
type MetaField struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Kind  string `json:"kind"` // tipo di dato del campo (string, date, enum…)
	Multi bool   `json:"multi,omitempty"`
}

// CriticalityValueNames: i nomi dei livelli di criticità delle applicazioni, comuni ai moduli che li
// usano come valori dei fatti (ValueNames). La mappa non si modifica: la leggono tutti.
var CriticalityValueNames = map[string]string{"low": "bassa", "medium": "media", "high": "alta", "critical": "critica"}

// CriticalityAliases: i nomi italiani dei livelli, per i fatti che li portano insieme al codice (FactInfo.Aliases).
var CriticalityAliases = []string{"bassa", "media", "alta", "critica"}

// ProcessMeta restituisce i metadati per l'editor del processo indicato.
func (s *Service) ProcessMeta(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string) (*ProcessMeta, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	_, typeID, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return nil, err
	}
	m := &ProcessMeta{Type: visibility.NamedKey{Key: t.Key, Name: t.Name}, Module: t.Module, Checks: s.GuardNames(), Actions: core.LocalizeActions(ctx, s.ActionSchemas())}
	m.Meanings = core.MeaningsFor(t.Key)
	m.FixedPhases = s.FixedPhasesOf(t.Key)
	q := processsql.New(tx)
	roleRows, err := q.ListObjectRolesByName(ctx)
	if err != nil {
		return nil, err
	}
	m.Roles = namedKeys(roleRows, func(r processsql.ListObjectRolesByNameRow) string { return sqlval.Deref(r.Key) },
		func(r processsql.ListObjectRolesByNameRow) string { return r.Name })
	groupRows, err := q.ListGroupsForEditor(ctx)
	if err != nil {
		return nil, err
	}
	m.Groups = namedKeys(groupRows, func(r processsql.ListGroupsForEditorRow) string { return r.Key },
		func(r processsql.ListGroupsForEditorRow) string { return r.Name })
	policies, err := q.ListApprovalPoliciesForType(ctx, typeID)
	if err != nil {
		return nil, err
	}
	m.Policies = []PolicyInfo{}
	for _, row := range policies {
		var body struct {
			Outcomes map[string]string `json:"outcomes"`
		}
		_ = json.Unmarshal(row.Rules, &body) // politica illeggibile: si mostra senza esiti
		p := PolicyInfo{ID: row.ID, Name: row.Name, Stage: row.Stage, Type: row.TypeKey, Outcomes: body.Outcomes}
		if p.Outcomes == nil {
			p.Outcomes = map[string]string{}
		}
		m.Policies = append(m.Policies, p)
	}
	if m.Facts, m.Sample, err = s.AvailableFacts(ctx, tx, actor, t, m.Roles); err != nil {
		return nil, err
	}
	if err := s.automationMeta(ctx, tx, typeID, m); err != nil {
		return nil, err
	}
	return m, s.markMeta(ctx, tx, m)
}

// markMeta segna i dati scritti dalle persone e ciò che dipende da un modulo spento: chi configura non
// deve scegliere azioni e controlli che non farebbero nulla.
func (s *Service) markMeta(ctx context.Context, tx pgx.Tx, m *ProcessMeta) error {
	off, err := modules.Off(ctx, tx)
	if err != nil {
		return err
	}
	inputs := s.InputFactsOf(m.Type.Key)
	for i := range m.Facts {
		f := &m.Facts[i]
		f.Input = f.Source == "field" || f.Source == "role" || slices.Contains(inputs, f.Key)
		f.Off = off[s.ModuleOfFact(m.Type.Key, f.Key)]
		f.Advanced = f.Advanced || f.Off
	}
	for i := range m.Actions {
		m.Actions[i].Off = s.ActionOff(off, m.Actions[i].Kind)
	}
	m.Types = slices.DeleteFunc(m.Types, func(k visibility.NamedKey) bool { return off[modules.OfType(k.Key)] })
	return nil
}

func (s *Service) automationMeta(ctx context.Context, tx pgx.Tx, typeID string, m *ProcessMeta) error {
	defs, err := fields.LoadTypeFields(ctx, tx, typeID)
	if err != nil {
		return err
	}
	m.Fields = []MetaField{}
	for _, d := range defs {
		if !d.Archived {
			m.Fields = append(m.Fields, MetaField{Key: d.Key, Name: d.Name, Kind: d.DataType, Multi: d.Multi})
		}
	}
	if m.Dates, err = s.DateSources(ctx, tx, typeID); err != nil {
		return err
	}
	q := processsql.New(tx)
	types, err := q.ListLinkableTypes(ctx)
	if err != nil {
		return err
	}
	m.Types = namedKeys(types, func(r processsql.ListLinkableTypesRow) string { return r.Key },
		func(r processsql.ListLinkableTypesRow) string { return r.Name })
	relations, err := q.ListRelationTypes(ctx)
	if err != nil {
		return err
	}
	m.Relations = namedKeys(relations, func(r processsql.ListRelationTypesRow) string { return r.Key },
		func(r processsql.ListRelationTypesRow) string { return r.Name })
	spaces, err := q.ListActiveSpaces(ctx)
	if err != nil {
		return err
	}
	m.Spaces = namedKeys(spaces, func(r processsql.ListActiveSpacesRow) string { return r.Key },
		func(r processsql.ListActiveSpacesRow) string { return r.Name })
	if m.Webhooks, err = q.ListWebhookNames(ctx); err != nil {
		return err
	}
	m.Templates = automation.TemplateNames
	return nil
}

// CatalogType è un tipo di elemento per cui si può creare un processo.
type CatalogType struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Module    string `json:"module"`
	Processes int    `json:"processes"`
}

// ProcessCatalog serve alla creazione di un processo: i tipi e i pacchetti di partenza.
type ProcessCatalog struct {
	Types    []CatalogType `json:"types"`
	Starters []core.Bundle `json:"starters"`
}

// Catalog elenca i tipi di elemento e i pacchetti di partenza registrati dai moduli.
func (s *Service) Catalog(ctx context.Context, tx pgx.Tx, actor core.Actor) (*ProcessCatalog, error) {
	if err := automation.RequireProcessAny(ctx, tx, actor); err != nil {
		return nil, err
	}
	types, err := processsql.New(tx).ListElementTypeCatalog(ctx)
	if err != nil {
		return nil, err
	}
	c := &ProcessCatalog{Types: make([]CatalogType, len(types))}
	for i, r := range types {
		c.Types[i] = CatalogType{Key: r.Key, Name: r.Name, Module: r.Module, Processes: int(r.Processes)}
	}
	s.Editor.Mu.RLock()
	c.Starters = slices.Clone(s.Editor.Starters)
	s.Editor.Mu.RUnlock()
	if c.Starters == nil {
		c.Starters = []core.Bundle{}
	}
	if lang := i18n.Lang(ctx); lang != i18n.Default {
		for i := range c.Starters {
			c.Starters[i].Name = i18n.Name(lang, c.Starters[i].Name)
		}
	}
	slices.SortFunc(c.Starters, func(a, b core.Bundle) int { return strings.Compare(a.Name, b.Name) })
	return c, nil
}

// CheckDefinition valida una definizione senza salvarla: gli stessi controlli della
// pubblicazione (coerenza interna e riferimenti ai dati del tenant). L'editor la
// chiama a ogni modifica per mostrare i problemi dal vivo.
func (s *Service) CheckDefinition(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, raw []byte, changes VersionChanges) ([]core.Problem, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, typeID, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	w, err := DecodeDefinition(raw)
	if err != nil {
		var ve *core.ValidationError
		if errors.As(err, &ve) {
			return []core.Problem{{Level: "error", Path: "definition", Msg: ve.Msg}}, nil
		}
		return nil, err
	}
	ps := Validate(w)
	refs, err := s.validateRefs(ctx, tx, w, typeID, changes)
	if err != nil {
		return nil, err
	}
	citing, err := s.citingProblems(ctx, tx, id, changes.phases())
	if err != nil {
		return nil, err
	}
	fixed, err := s.fixedPhaseProblems(ctx, tx, typeID, w)
	if err != nil {
		return nil, err
	}
	// Mai nil: chi legge conta gli elementi dell'elenco anche quando non c'è nessun problema.
	return append([]core.Problem{}, slices.Concat(ps, refs, citing, fixed)...), nil
}

// FactsOfType elenca i fatti disponibili per un tipo di elemento (per i costruttori di
// condizioni fuori dall'editor dei processi, come quello dei questionari). Chi legge deve
// poter configurare: i valori d'esempio vengono da un elemento reale.
func (s *Service) FactsOfType(ctx context.Context, tx pgx.Tx, actor core.Actor, typeKey string) ([]core.FactInfo, error) {
	if err := automation.RequireProcessAny(ctx, tx, actor); err != nil {
		return nil, err
	}
	t, err := core.LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	roleRows, err := processsql.New(tx).ListObjectRolesByName(ctx)
	if err != nil {
		return nil, err
	}
	roles := namedKeys(roleRows, func(r processsql.ListObjectRolesByNameRow) string { return sqlval.Deref(r.Key) },
		func(r processsql.ListObjectRolesByNameRow) string { return r.Name })
	out, _, err := s.AvailableFacts(ctx, tx, actor, t, roles)
	return out, err
}
