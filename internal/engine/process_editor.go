package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Editor visuale dei processi.
// Qui ci sono i metadati che servono all'editor (ruoli, gruppi, controlli, politiche
// di approvazione, fatti disponibili, tipi di azione delle regole), il catalogo per
// creare un processo (tipi e pacchetti di partenza) e la validazione senza salvataggio.
// I moduli descrivono i loro fatti, le loro azioni e i loro pacchetti con
// DescribeFacts, DescribeAction e Starter, alla registrazione.

// FactInfo descrive un fatto usabile nelle condizioni.
type FactInfo struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`              // text | number | bool | date | presence
	Example string   `json:"example,omitempty"` // valore di esempio (da un elemento del tipo, se c'è)
	Values  []string `json:"values,omitempty"`  // valori suggeriti
	// ValueNames: il nome leggibile dei valori che sono codici (valore → nome), scritto in italiano
	// come Name e portato nella lingua di chi chiama. Le condizioni salvate tengono il codice: il
	// nome serve solo a mostrarle a parole e a proporre i valori nell'editor.
	ValueNames map[string]string `json:"value_names,omitempty"`
	Source     string            `json:"source"` // base | modulo | campo | ruolo | elemento
	// Advanced: dato fuori contesto (es. un ruolo che nessun elemento del tipo usa). L'editor lo
	// mostra solo in modalità «avanzato».
	Advanced bool `json:"advanced,omitempty"`
}

// ActionField è un parametro di un tipo di azione delle regole.
type ActionField struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Kind     string `json:"kind"` // role | group | member | phase | bool | text
	Required bool   `json:"required,omitempty"`
	Help     string `json:"help,omitempty"`
}

// ActionSchema descrive un tipo di azione delle regole per l'editor. Un tipo che
// l'editor non conosce si modifica con un modulo generico chiave/valore.
type ActionSchema struct {
	Kind        string        `json:"kind"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Fields      []ActionField `json:"fields"`
	// OneOf: parametri alternativi, ne va indicato esattamente uno (es. gruppo oppure membro).
	OneOf []string `json:"one_of,omitempty"`
}

// assignRole è l'unico tipo di azione del motore (vedi runAction).
var assignRole = ActionSchema{
	Kind: "assign_role", Name: "Assegna un ruolo",
	Description: "Assegna un ruolo sull'elemento a un gruppo o a un membro.",
	Fields: []ActionField{
		{Key: "role", Name: "Ruolo", Kind: "role", Required: true},
		{Key: "group", Name: "Gruppo", Kind: "group"},
		{Key: "member", Name: "Membro", Kind: "member"},
		{Key: "replace", Name: "Sostituisce i titolari attuali", Kind: "bool",
			Help: "Se attivo, chi ha già il ruolo lo perde; altrimenti si aggiunge."},
	},
	OneOf: []string{"group", "member"},
}

// editorRegistry raccoglie le descrizioni registrate dai moduli all'avvio.
type editorRegistry struct {
	mu       sync.RWMutex
	facts    map[string][]FactInfo // per chiave del tipo
	modFacts map[string][]FactInfo // per modulo, per i tipi senza fatti propri
	actions  []ActionSchema
	starters []Bundle
	dates    map[string][]DateSource  // date dei moduli per gli eventi «at:», per chiave del tipo
	parents  map[string][]parentFacts // campi di un altro elemento offerti come fatti con prefisso (parent_facts.go)
}

// DescribeFacts dà nome, tipo e valori suggeriti ai fatti che un modulo fornisce per un
// tipo di elemento (vedi Facts). Servono all'editor anche quando non c'è ancora
// nessun elemento del tipo da cui ricavarli.
func (s *Service) DescribeFacts(typeKey string, facts ...FactInfo) {
	r := &s.editor
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.facts == nil {
		r.facts = map[string][]FactInfo{}
	}
	for _, f := range facts {
		f.Key = strings.ToLower(f.Key)
		if f.Source == "" {
			f.Source = "module"
		}
		if f.Kind == "" {
			f.Kind = "text"
		}
		r.facts[typeKey] = append(r.facts[typeKey], f)
	}
}

// DescribeFactsModule descrive i fatti di FactsModule: valgono per i tipi del modulo che non
// hanno una descrizione propria (DescribeFacts).
func (s *Service) DescribeFactsModule(module string, facts ...FactInfo) {
	r := &s.editor
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.modFacts == nil {
		r.modFacts = map[string][]FactInfo{}
	}
	for _, f := range facts {
		f.Key = strings.ToLower(f.Key)
		if f.Source == "" {
			f.Source = "module"
		}
		if f.Kind == "" {
			f.Kind = "text"
		}
		r.modFacts[module] = append(r.modFacts[module], f)
	}
}

// DescribeAction registra lo schema di un tipo di azione delle regole (per l'editor).
// Uno schema con lo stesso tipo sostituisce il precedente.
func (s *Service) DescribeAction(a ActionSchema) {
	r := &s.editor
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions = slices.DeleteFunc(r.actions, func(x ActionSchema) bool { return x.Kind == a.Kind })
	r.actions = append(r.actions, a)
}

// ActionSchemas elenca i tipi di azione: assign_role e poi quelli registrati dai moduli.
func (s *Service) ActionSchemas() []ActionSchema {
	r := &s.editor
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := append([]ActionSchema{assignRole}, automationSchemas...)
	described := map[string]bool{assignRole.Kind: true}
	for _, a := range automationSchemas {
		described[a.Kind] = true
	}
	for _, a := range r.actions {
		if !described[a.Kind] {
			described[a.Kind] = true
			out = append(out, a)
		}
	}
	// I tipi registrati da un modulo senza descrizione si modificano con il modulo generico.
	for k := range s.hooks.Actions {
		if !described[k] {
			out = append(out, ActionSchema{Kind: k, Name: k, Fields: []ActionField{}})
		}
	}
	slices.SortStableFunc(out[1+len(automationSchemas):], func(a, b ActionSchema) int { return strings.Compare(a.Name, b.Name) })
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
	r := &s.editor
	r.mu.Lock()
	defer r.mu.Unlock()
	r.starters = slices.DeleteFunc(r.starters, func(x Bundle) bool { return x.Key == b.Key })
	r.starters = append(r.starters, *b)
}

// NamedKey è una coppia chiave e nome (ruoli, gruppi, categorie).
type NamedKey struct {
	Key  string `json:"key"`
	Name string `json:"name"`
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
	Type     NamedKey       `json:"type"`
	Module   string         `json:"module"`
	Roles    []NamedKey     `json:"roles"`
	Groups   []NamedKey     `json:"groups"` // key = id del gruppo; nelle regole si usa il nome
	Checks   []string       `json:"checks"`
	Policies []PolicyInfo   `json:"policies"`
	Facts    []FactInfo     `json:"facts"`
	Sample   string         `json:"sample,omitempty"` // elemento da cui vengono gli esempi
	Actions  []ActionSchema `json:"actions"`
	// Automazioni (automation.go): campi del tipo (eventi «change:», azione set_field), date
	// (eventi «at:»), tipi e relazioni (create_linked), webhook (per nome), segnaposto dei modelli.
	Fields    []MetaField  `json:"fields"`
	Dates     []DateSource `json:"dates"`
	Types     []NamedKey   `json:"types"`
	Relations []NamedKey   `json:"relations"`
	Webhooks  []string     `json:"webhooks"`
	Spaces    []NamedKey   `json:"spaces"`
	Templates []string     `json:"templates"`
	// Meanings: che cosa può essere una fase di questo tipo per il programma (meaning.go); vuoto se il
	// tipo non ne usa.
	Meanings []MeaningInfo `json:"meanings"`
}

// MetaField è un campo del tipo per l'editor delle automazioni.
type MetaField struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Kind  string `json:"kind"` // tipo di dato del campo (string, date, enum…)
	Multi bool   `json:"multi,omitempty"`
}

var phaseCategoryNames = []NamedKey{{"todo", "da iniziare"}, {"in_progress", "in corso"}, {"done", "conclusa"}, {"cancelled", "annullata"}}

// CriticalityValueNames: i nomi dei livelli di criticità delle applicazioni, comuni ai moduli che li
// usano come valori dei fatti (ValueNames). La mappa non si modifica: la leggono tutti.
var CriticalityValueNames = map[string]string{"low": "bassa", "medium": "media", "high": "alta", "critical": "critica"}

// phaseCategoryValueNames: i nomi delle categorie come nomi dei valori del fatto «category».
func phaseCategoryValueNames() map[string]string {
	out := make(map[string]string, len(phaseCategoryNames))
	for _, c := range phaseCategoryNames {
		out[c.Key] = c.Name
	}
	return out
}

// ProcessMeta restituisce i metadati per l'editor del processo indicato.
func (s *Service) ProcessMeta(ctx context.Context, tx pgx.Tx, actor Actor, ref string) (*ProcessMeta, error) {
	if err := requireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	_, typeID, err := resolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	t, err := loadTypeByID(ctx, tx, typeID)
	if err != nil {
		return nil, err
	}
	m := &ProcessMeta{Type: NamedKey{t.Key, t.Name}, Module: t.Module, Checks: s.GuardNames(), Actions: localizeActions(ctx, s.ActionSchemas())}
	m.Meanings = MeaningsFor(t.Key)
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
	if m.Facts, m.Sample, err = s.availableFacts(ctx, tx, actor, t, m.Roles); err != nil {
		return nil, err
	}
	if err := s.automationMeta(ctx, tx, typeID, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *Service) automationMeta(ctx context.Context, tx pgx.Tx, typeID string, m *ProcessMeta) error {
	defs, err := loadTypeFields(ctx, tx, typeID)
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
	m.Templates = TemplateNames
	return nil
}

// availableFacts elenca i fatti del tipo: quelli di base, quelli descritti dai moduli,
// i campi personalizzati, i ruoli e, se esiste un elemento del tipo, i suoi fatti con
// i valori come esempio (così compaiono anche i fatti che nessuno ha descritto).
func (s *Service) availableFacts(ctx context.Context, tx pgx.Tx, actor Actor, t *TypeInfo, roles []NamedKey) ([]FactInfo, string, error) {
	out, sample, err := s.availableFactsIt(ctx, tx, actor, t, roles)
	return localizeFacts(ctx, out), sample, err
}

// availableFactsIt elenca i fatti con i nomi nella lingua dei moduli (italiano); availableFacts
// li porta nella lingua di chi chiama.
func (s *Service) availableFactsIt(ctx context.Context, tx pgx.Tx, actor Actor, t *TypeInfo, roles []NamedKey) ([]FactInfo, string, error) {
	fs := &factSet{idx: map[string]int{}, out: []FactInfo{}}
	q := processsql.New(tx)
	if err := s.addBaseFacts(ctx, q, t, fs); err != nil {
		return nil, "", err
	}
	if err := s.addFieldFacts(ctx, tx, t, fs); err != nil {
		return nil, "", err
	}
	if err := addRoleFacts(ctx, q, t, roles, fs); err != nil {
		return nil, "", err
	}
	key, err := s.addSampleFacts(ctx, tx, actor, q, t, fs)
	if err != nil {
		return nil, "", err
	}
	return fs.out, key, nil
}

// factSet raccoglie i dati disponibili senza doppioni, completando quelli già noti.
type factSet struct {
	out []FactInfo
	idx map[string]int
}

// add inserisce un dato; se la chiave c'è già ne completa solo gli esempi e i valori mancanti.
func (fs *factSet) add(f FactInfo) {
	if i, ok := fs.idx[f.Key]; ok {
		// Già noto: si completano solo i dati mancanti.
		if fs.out[i].Example == "" {
			fs.out[i].Example = f.Example
		}
		if len(fs.out[i].Values) == 0 {
			fs.out[i].Values = f.Values
		}
		if len(fs.out[i].ValueNames) == 0 {
			fs.out[i].ValueNames = f.ValueNames
		}
		return
	}
	fs.idx[f.Key] = len(fs.out)
	fs.out = append(fs.out, f)
}

// addBaseFacts aggiunge i dati di ogni elemento (tipo, fase, categoria, spazio) e quelli descritti dal modulo.
func (s *Service) addBaseFacts(ctx context.Context, q *processsql.Queries, t *TypeInfo, fs *factSet) error {
	phases := make([]string, 0, len(t.options))
	for _, o := range t.options {
		phases = append(phases, o.Name)
	}
	cats := make([]string, 0, len(phaseCategoryNames))
	for _, c := range phaseCategoryNames {
		cats = append(cats, c.Key)
	}
	spaces, err := q.ListSpaceKeysOfType(ctx, t.ID)
	if err != nil {
		return err
	}
	fs.add(FactInfo{Key: "type", Name: "Tipo di elemento", Kind: "text", Values: []string{t.Name}, Source: "base"})
	fs.add(FactInfo{Key: "state", Name: "Fase attuale", Kind: "text", Values: phases, Source: "base"})
	fs.add(FactInfo{Key: "category", Name: "Categoria della fase", Kind: "text", Values: cats, ValueNames: phaseCategoryValueNames(), Source: "base"})
	fs.add(FactInfo{Key: "space", Name: "Spazio", Kind: "text", Values: spaces, Source: "base"})

	s.editor.mu.RLock()
	described := slices.Clone(s.editor.facts[t.Key])
	if len(described) == 0 {
		described = slices.Clone(s.editor.modFacts[t.Module])
	}
	s.editor.mu.RUnlock()
	for _, f := range described {
		fs.add(f)
	}
	return nil
}

// addFieldFacts aggiunge i campi del tipo e quelli dell'elemento genitore (con prefisso).
func (s *Service) addFieldFacts(ctx context.Context, tx pgx.Tx, t *TypeInfo, fs *factSet) error {
	defs, err := loadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return err
	}
	for _, d := range defs {
		f, err := fieldFactInfo(ctx, tx, d, "", "")
		if err != nil {
			return err
		}
		fs.add(f)
	}
	// Campi di un altro elemento (il progetto del work package), con prefisso.
	pfs, err := s.parentFactInfos(ctx, tx, t.Key)
	if err != nil {
		return err
	}
	for _, f := range pfs {
		fs.add(f)
	}
	return nil
}

// addRoleFacts aggiunge un dato di presenza per ogni ruolo, nascondendo come avanzati quelli mai assegnati.
func addRoleFacts(ctx context.Context, q *processsql.Queries, t *TypeInfo, roles []NamedKey, fs *factSet) error {
	// Due ruoli con lo stesso nome (es. «Compliance») si distinguono con la chiave.
	byName := map[string]int{}
	for _, r := range roles {
		byName[strings.ToLower(r.Name)]++
	}
	// Nel contesto del tipo stanno i ruoli che qualche suo elemento ha già assegnato. Se nessuno è
	// in uso (tenant nuovo) non si nasconde nulla: sarebbe un menu vuoto.
	usedKeys, err := q.ListUsedRoleKeysOfType(ctx, t.ID)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, k := range usedKeys {
		used[sqlval.Deref(k)] = true
	}
	for _, r := range roles {
		name := "Ruolo " + r.Name
		if byName[strings.ToLower(r.Name)] > 1 {
			name += " (" + r.Key + ")"
		}
		fs.add(FactInfo{Key: "role." + r.Key, Name: name, Kind: "presence", Source: "role", Advanced: len(used) > 0 && !used[r.Key]})
	}
	return nil
}

// addSampleFacts aggiunge gli esempi presi dall'elemento più recente del tipo che chi configura può leggere.
func (s *Service) addSampleFacts(ctx context.Context, tx pgx.Tx, actor Actor, q *processsql.Queries, t *TypeInfo, fs *factSet) (string, error) {
	sampleID, err := q.LatestSampleElementOfType(ctx, t.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	el, err := s.Get(ctx, tx, actor, sampleID)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	facts, err := s.ElementFacts(ctx, tx, el)
	if err != nil {
		return "", err
	}
	keys := make([]string, 0, len(facts))
	for k := range facts {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		vals := facts[k]
		if len(vals) == 0 {
			continue
		}
		if strings.HasPrefix(k, "role.") {
			continue // i ruoli sono già elencati sopra, con il loro nome
		}
		f := FactInfo{Key: k, Name: factLabel(k), Kind: valueKind(vals[0]), Example: exampleOf(vals), Source: "element"}
		if f.Kind == "text" {
			f.Values = textValues(vals)
		}
		fs.add(f)
	}
	return el.Key, nil
}

// factLabel dà un nome leggibile a un fatto che nessun modulo ha descritto: la chiave senza
// trattini bassi, con la prima lettera maiuscola («open_children» diventa «Figli aperti»).
func factLabel(key string) string {
	t := strings.ReplaceAll(key, "_", " ")
	if t == "" {
		return key
	}
	r := []rune(t)
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

func fieldKind(dataType string) string {
	switch dataType {
	case "integer", "duration", "decimal", "money":
		return "number"
	case "boolean":
		return "bool"
	case "date":
		return "date"
	}
	return "text"
}

func valueKind(v any) string {
	switch x := v.(type) {
	case float64:
		return "number"
	case bool:
		return "bool"
	case string:
		if len(x) == 10 {
			if _, err := time.Parse(time.DateOnly, x); err == nil {
				return "date"
			}
		}
	}
	return "text"
}

func formatFact(v any) string {
	switch x := v.(type) {
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "sì"
		}
		return "no"
	case string:
		return x
	}
	return ""
}

// exampleOf mostra i valori di un fatto, accorciati.
func exampleOf(vals []any) string {
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		if s := formatFact(v); s != "" {
			parts = append(parts, s)
		}
	}
	s := strings.Join(parts, ", ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:59]) + "…"
	}
	return s
}

func textValues(vals []any) []string {
	out := []string{}
	for _, v := range vals {
		if s, ok := v.(string); ok && s != "" && !slices.Contains(out, s) && len(out) < 20 {
			out = append(out, s)
		}
	}
	return out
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
	Starters []Bundle      `json:"starters"`
}

// Catalog elenca i tipi di elemento e i pacchetti di partenza registrati dai moduli.
func (s *Service) Catalog(ctx context.Context, tx pgx.Tx, actor Actor) (*ProcessCatalog, error) {
	if err := requireProcessAny(ctx, tx, actor); err != nil {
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
	s.editor.mu.RLock()
	c.Starters = slices.Clone(s.editor.starters)
	s.editor.mu.RUnlock()
	if c.Starters == nil {
		c.Starters = []Bundle{}
	}
	if lang := i18n.Lang(ctx); lang != i18n.Default {
		for i := range c.Starters {
			c.Starters[i].Name = i18n.Name(lang, c.Starters[i].Name)
		}
	}
	slices.SortFunc(c.Starters, func(a, b Bundle) int { return strings.Compare(a.Name, b.Name) })
	return c, nil
}

// CheckDefinition valida una definizione senza salvarla: gli stessi controlli della
// pubblicazione (coerenza interna e riferimenti ai dati del tenant). L'editor la
// chiama a ogni modifica per mostrare i problemi dal vivo.
func (s *Service) CheckDefinition(ctx context.Context, tx pgx.Tx, actor Actor, ref string, raw []byte) ([]Problem, error) {
	if err := requireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	_, typeID, err := resolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	w, err := DecodeDefinition(raw)
	if err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			return []Problem{{Level: "error", Path: "definition", Msg: ve.Msg}}, nil
		}
		return nil, err
	}
	ps := Validate(w)
	refs, err := s.validateRefs(ctx, tx, w, typeID)
	if err != nil {
		return nil, err
	}
	return append(ps, refs...), nil
}

// FactsOfType elenca i fatti disponibili per un tipo di elemento (per i costruttori di
// condizioni fuori dall'editor dei processi, come quello dei questionari). Chi legge deve
// poter configurare: i valori d'esempio vengono da un elemento reale.
func (s *Service) FactsOfType(ctx context.Context, tx pgx.Tx, actor Actor, typeKey string) ([]FactInfo, error) {
	if err := requireProcessAny(ctx, tx, actor); err != nil {
		return nil, err
	}
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	roleRows, err := processsql.New(tx).ListObjectRolesByName(ctx)
	if err != nil {
		return nil, err
	}
	roles := namedKeys(roleRows, func(r processsql.ListObjectRolesByNameRow) string { return sqlval.Deref(r.Key) },
		func(r processsql.ListObjectRolesByNameRow) string { return r.Name })
	out, _, err := s.availableFacts(ctx, tx, actor, t, roles)
	return out, err
}
