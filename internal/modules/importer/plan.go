package importer

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/importer/internal/importsql"
	"regia/internal/platform/db"
)

// Il piano è l'import calcolato in memoria contro i dati attuali del tenant: per ogni issue
// tipo, fase, persone, campi, genitore e sprint già risolti, con gli errori e gli avvisi
// riga per riga. Serve all'anteprima (che non salva niente) e all'esecuzione, che lo
// scrive a lotti. Gli oggetti da creare (spazio, campi, opzioni, membro «importato»,
// sprint) sono elencati qui e creati da prepare, dentro la transazione che scrive.

// RowError è un problema di una riga del file (o di una issue dell'API).
type RowError struct {
	Line    int    `json:"line,omitempty"`
	Key     string `json:"key,omitempty"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
	Level   string `json:"level"` // error | warning
}

type typeTarget struct {
	info    *engine.TypeInfo
	initial engine.State
	defs    []engine.FieldDef
}

type fieldMeta struct {
	id, key, name, dataType string
	multi                   bool
	optionSetID             *string
	options                 map[string]string // nome in minuscolo → id
	optionNames             map[string]string // nome in minuscolo → nome com'è scritto
	newOptions              []string          // opzioni da creare (nomi)
	archived, isNew         bool
	hasValues               bool
	types                   map[string]bool // tipi a cui è associato
	hoursPerDay             float64
}

type pComment struct {
	key     string
	author  *string // membro; nil = membro «importato»
	created time.Time
	body    string
}

type pWorklog struct {
	key     string
	member  *string // nil = membro «importato»
	day     time.Time
	minutes int
	text    string
}

type pLink struct {
	relType           string
	source, target    int    // indici del piano (-1 = elemento esistente)
	sourceID, target2 string // id degli elementi esistenti
}

type pIssue struct {
	src      *Issue
	id       string
	existing bool
	version  int
	typ      string
	state    engine.State
	number   int64
	title    string
	body     string
	assignee *string
	reporter *string
	created  time.Time
	updated  time.Time
	resolved *time.Time
	start    *time.Time
	due      *time.Time
	parentID *string
	parent   int // indice del genitore nel piano, -1
	depth    int
	sprint   int              // indice dello sprint, -1
	raw      map[string][]any // valori dei campi per chiave, prima di risolvere le opzioni
	fields   map[string]any   // campi personalizzati: chiavi e tipi li decide l'utente con la mappatura
	comments []pComment
	worklogs []pWorklog
	atts     []Attachment // da scaricare (solo API)
	userNote map[string]string
}

type pSprint struct {
	name     string
	key      string // chiave d'origine
	id       string
	existing bool
	state    string // planned | active | closed
	start    *time.Time
	end      *time.Time
	goal     string
}

type plan struct {
	runID    string
	byImport map[string]bool // oggetti creati da un import (campi, spazi): si riusano
	m        *Mapping
	ds       *Dataset
	system   string
	loc      *time.Location
	dateFmt  string
	actor    engine.Actor
	issues   []*pIssue // in ordine di profondità: i genitori prima dei figli
	sprints  []*pSprint
	links    []pLink
	errors   []RowError
	warnings []string
	types    map[string]*typeTarget
	fields   map[string]*fieldMeta // per chiave
	space    struct {
		id, key, name string
		isNew         bool
		team          string
	}
	keepNumbers   bool
	needHolder    bool
	holderName    string
	holderID      string
	priorityField string
	labelsField   string
	originField   string
	estimateField string
	members       map[string]memberRow
	skipped       int
	unmapped      map[string]int // stati senza fase: "tipo/stato" → elementi
	relTypes      map[string]string
	counts        map[string]int // per tipo
	created       int
	updated       int
	attLinks      int
}

type memberRow struct {
	id, name, email, status string
}

const (
	maxErrorsKept  = 1000
	originFieldKey = "origine"
)

func (p *plan) addError(is *Issue, field, format string, args ...any) {
	if len(p.errors) < maxErrorsKept {
		p.errors = append(p.errors, RowError{Line: is.Line, Key: is.Key, Field: field, Message: fmt.Sprintf(format, args...), Level: "error"})
	}
}

func (p *plan) addWarning(is *Issue, field, format string, args ...any) {
	if len(p.errors) < maxErrorsKept {
		p.errors = append(p.errors, RowError{Line: is.Line, Key: is.Key, Field: field, Message: fmt.Sprintf(format, args...), Level: "warning"})
	}
}

func (p *plan) errorCount() (errs, warns int) {
	for _, e := range p.errors {
		if e.Level == "error" {
			errs++
		} else {
			warns++
		}
	}
	return
}

// buildPlan calcola il piano. Non scrive nulla.
func buildPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ds *Dataset, m *Mapping, runID string) (*plan, error) {
	issues, _, _ := issuesOf(ds, m.Columns)
	p := &plan{runID: runID, byImport: map[string]bool{}, m: m, ds: ds, system: ds.System, loc: m.location(), dateFmt: m.DateFormat, actor: actor,
		types: map[string]*typeTarget{}, fields: map[string]*fieldMeta{}, members: map[string]memberRow{},
		unmapped: map[string]int{}, relTypes: map[string]string{}, counts: map[string]int{}}
	if p.dateFmt == "" {
		p.dateFmt = "auto"
	}
	p.holderName = "Importato da " + map[string]string{"jira": "Jira", "youtrack": "YouTrack"}[ds.System]
	if p.holderName == "Importato da " {
		p.holderName = "Importato da CSV"
	}
	if err := p.loadTenant(ctx, tx); err != nil {
		return nil, err
	}
	if err := p.resolveSpace(ctx, tx); err != nil {
		return nil, err
	}
	if err := p.resolveFields(); err != nil {
		return nil, err
	}
	byKey, byID, keys := p.planIssues(issues)
	if err := p.resolveExisting(ctx, tx, keys); err != nil {
		return nil, err
	}
	if err := p.resolveSprints(ctx, tx); err != nil {
		return nil, err
	}
	if err := p.resolveParents(ctx, tx, byKey, byID); err != nil {
		return nil, err
	}
	if err := p.resolveLinks(ctx, tx, byKey); err != nil {
		return nil, err
	}
	if err := p.resolveNumbers(ctx, tx); err != nil {
		return nil, err
	}
	p.order()
	p.tally()
	p.warnUnmappedStates()
	sort.Strings(p.warnings)
	return p, nil
}

// planIssues trasforma le righe in elementi del piano saltando le chiavi ripetute; restituisce gli indici per chiave e per id.
func (p *plan) planIssues(issues []Issue) (byKey, byID map[string]int, keys []string) {
	// Ultima occorrenza di ogni chiave.
	last := map[string]int{}
	for i, is := range issues {
		last[strings.ToUpper(is.Key)] = i
	}
	byKey = map[string]int{}
	byID = map[string]int{}
	for i := range issues {
		is := &issues[i]
		if last[strings.ToUpper(is.Key)] != i {
			p.addWarning(is, "key", "chiave ripetuta più avanti nel file: questa riga si salta")
			continue
		}
		pi := p.issue(is)
		if pi == nil {
			continue
		}
		byKey[strings.ToUpper(is.Key)] = len(p.issues)
		if is.ID != "" {
			byID[is.ID] = len(p.issues)
		}
		keys = append(keys, is.Key)
		p.issues = append(p.issues, pi)
	}
	return byKey, byID, keys
}

// tally conta tipi, creazioni e aggiornamenti e segna i campi che hanno almeno un valore.
func (p *plan) tally() {
	for _, pi := range p.issues {
		for k := range pi.raw {
			if f := p.fields[k]; f != nil {
				f.hasValues = true
			}
		}
		p.counts[pi.typ]++
		if pi.existing {
			p.updated++
		} else {
			p.created++
		}
	}
}

// warnUnmappedStates aggiunge un avviso per ogni stato senza fase corrispondente.
func (p *plan) warnUnmappedStates() {
	for k, n := range p.unmapped {
		t, st, _ := strings.Cut(k, "/")
		p.warnings = append(p.warnings, fmt.Sprintf("%d elementi %s con lo stato «%s» senza fase corrispondente: vanno nella fase iniziale", n, t, st))
	}
}

func (p *plan) loadTenant(ctx context.Context, tx pgx.Tx) error {
	for _, t := range WorkTypes {
		ti, err := engine.LoadType(ctx, tx, t)
		if err != nil {
			var ve *engine.ValidationError
			if errors.As(err, &ve) {
				return engine.InvalidCode("validation.importer.work_not_configured", "work", "il work management non è configurato: esegui «regia tenant provision»")
			}
			return err
		}
		tt := &typeTarget{info: ti}
		if ti.Workflow != nil && ti.Workflow.Initial != "" {
			for _, s := range ti.States {
				if strings.EqualFold(s.Name, ti.Workflow.Initial) {
					tt.initial = s
				}
			}
		}
		if tt.initial.ID == "" && len(ti.States) > 0 {
			tt.initial = ti.States[0]
		}
		p.types[t] = tt
	}
	return p.loadCatalogs(ctx, tx)
}

// loadCatalogs legge dal database gli oggetti già presenti che il piano deve riconoscere.
func (p *plan) loadCatalogs(ctx context.Context, tx pgx.Tx) error {
	q := importsql.New(tx)
	roots, err := q.ListImportCreatedRoots(ctx)
	if err != nil {
		return err
	}
	for _, id := range roots {
		p.byImport[id] = true
	}
	members, err := q.ListMembersForPlan(ctx)
	if err != nil {
		return err
	}
	for _, m := range members {
		mr := memberRow{id: m.ID, name: m.DisplayName, email: m.Email, status: m.Status}
		p.members[mr.id] = mr
		if mr.name == p.holderName && mr.email == "" {
			p.holderID = mr.id
		}
	}
	if p.holderID != "" {
		if service, err := q.IsServiceMember(ctx, p.holderID); err != nil || !service {
			p.holderID = ""
		}
	}
	fields, err := q.ListFieldsForPlan(ctx)
	if err != nil {
		return err
	}
	for _, f := range fields {
		fm := fieldMeta{id: f.ID, key: f.Key, name: f.Name, dataType: f.DataType, multi: f.IsMulti, optionSetID: f.OptionSetID,
			archived: f.Archived, hoursPerDay: f.HoursPerDay, types: map[string]bool{}, options: map[string]string{}, optionNames: map[string]string{}}
		for _, t := range f.Types {
			fm.types[t] = true
		}
		p.fields[fm.key] = &fm
	}
	options, err := q.ListFieldOptionsForPlan(ctx)
	if err != nil {
		return err
	}
	for _, o := range options {
		if fm := p.fields[o.Key]; fm != nil {
			fm.options[strings.ToLower(o.Name)] = o.ID
			fm.optionNames[strings.ToLower(o.Name)] = o.Name
		}
	}
	relations, err := q.ListRelationTypeIDs(ctx)
	if err != nil {
		return err
	}
	for _, r := range relations {
		p.relTypes[r.Key] = r.ID
	}
	return nil
}

func (p *plan) resolveSpace(ctx context.Context, tx pgx.Tx) error {
	key := strings.ToUpper(strings.TrimSpace(p.m.Space.Key))
	q := importsql.New(tx)
	sp, err := q.GetSpaceByKey(ctx, key)
	id, name := sp.ID, sp.Name
	switch {
	case p.m.Space.Mode == "existing":
		if errors.Is(err, pgx.ErrNoRows) {
			return engine.NotFound("space", "space", "lo spazio %s non esiste", key)
		}
		if err != nil {
			return err
		}
		allowed, err := q.CountWorkTypesInSpace(ctx, importsql.CountWorkTypesInSpaceParams{SpaceID: id, Keys: WorkTypes})
		if err != nil {
			return err
		}
		if int(allowed) < len(WorkTypes) {
			return engine.InvalidParams("validation.importer.space_not_team", "space", map[string]any{"key": key}, "lo spazio %s non è uno spazio di team: scegli lo spazio di un team o creane uno nuovo", key)
		}
		p.space.id, p.space.key, p.space.name = id, key, name
	default:
		if err == nil && p.byImport[id] {
			// Spazio creato da un import precedente (o da questo, interrotto): si riusa.
			p.space.id, p.space.key, p.space.name = id, key, name
			p.keepNumbers = p.m.Space.KeepNumbers
			return nil
		}
		if err == nil {
			return engine.Duplicate("space", "la chiave %s è già usata dallo spazio «%s»: scegli un'altra chiave o importa in quello spazio", key, name)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if engine.ReservedSpaceKey(key) {
			return engine.InvalidParams("validation.space_key_reserved", "space", map[string]any{"key": key}, "la chiave %s è riservata alle chiavi di un tipo di elemento", key)
		}
		teamUsed, err := q.TeamNameUsed(ctx, strings.TrimSpace(p.m.Space.TeamName))
		if err != nil {
			return err
		}
		if teamUsed {
			return engine.Duplicate("space", "esiste già un team «%s»: scegli il suo spazio o un altro nome", strings.TrimSpace(p.m.Space.TeamName))
		}
		p.space.id, p.space.key, p.space.name, p.space.isNew, p.space.team = db.NewID(), key, strings.TrimSpace(p.m.Space.TeamName), true, strings.TrimSpace(p.m.Space.TeamName)
		p.keepNumbers = p.m.Space.KeepNumbers
	}
	return nil
}

// resolveFields controlla i campi di destinazione e prepara quelli nuovi.
func (p *plan) resolveFields() error {
	if f, ok := p.fields[originFieldKey]; ok {
		if f.dataType != "string" {
			return engine.Duplicate("fields", "il campo «origine» esiste già con un tipo diverso da testo: rinominane la chiave")
		}
	} else {
		p.ensureNewField(originFieldKey, "Origine", "string", false) //nolint:errcheck // non può fallire: la chiave è libera
	}
	p.originField = originFieldKey
	if f, ok := p.fields["stima"]; ok && f.dataType == "duration" && !f.archived {
		p.estimateField = "stima"
	}
	for src, t := range p.m.Fields {
		if _, err := p.checkFieldTarget("fields", src, t); err != nil {
			return err
		}
	}
	var err error
	if p.m.Labels.Mode != "" && p.m.Labels.Mode != "ignore" {
		t := p.m.Labels
		if t.Mode == "new" {
			t.Multi = true
		}
		if p.labelsField, err = p.checkFieldTarget("labels", "etichette", t); err != nil {
			return err
		}
		if f := p.fields[p.labelsField]; f != nil && f.dataType != "enum" && f.dataType != "string" {
			return engine.InvalidCode("validation.importer.labels_field", "labels", "le etichette vanno in un campo a scelta o di testo")
		}
	}
	if k := p.m.Priority.Field; k != "" {
		f, ok := p.fields[k]
		if !ok || f.dataType != "enum" || f.archived {
			return engine.InvalidCode("validation.importer.priority_field", "priority", "la priorità va in un campo a scelta esistente (es. Priorità)")
		}
		p.priorityField = k
	}
	return nil
}

// ensureNewField restituisce il campo da creare, riusando quello creato da un import precedente.
func (p *plan) ensureNewField(key, name, dataType string, multi bool) (*fieldMeta, error) {
	if f, ok := p.fields[key]; ok {
		if f.isNew || (p.byImport[f.id] && f.dataType == dataType && !f.archived) {
			return f, nil // campo creato da un import precedente: si riusa
		}
		return nil, engine.Duplicate("fields", "la chiave %q è già usata dal campo «%s»: scegli «campo esistente» o un'altra chiave", key, f.name)
	}
	f := &fieldMeta{id: db.NewID(), key: key, name: strings.TrimSpace(name), dataType: dataType, multi: multi, isNew: true,
		options: map[string]string{}, optionNames: map[string]string{}, types: map[string]bool{}, hoursPerDay: 8}
	p.fields[key] = f
	return f, nil
}

// checkFieldTarget verifica la destinazione scelta per un campo e ne restituisce la chiave.
func (p *plan) checkFieldTarget(section, src string, t FieldTarget) (string, error) {
	switch t.Mode {
	case "existing":
		f, ok := p.fields[t.Key]
		if !ok {
			return "", engine.NotFound(section, "", "%s: il campo %q non esiste", src, t.Key)
		}
		if f.archived {
			return "", engine.InvalidParams("validation.importer.field_archived", section, map[string]any{"source": src, "field": f.name}, "%s: il campo «%s» è archiviato", src, f.name)
		}
		switch f.dataType {
		case "money", "group", "element", "version", "state":
			return "", engine.InvalidParams("validation.importer.field_type_unsupported", section, map[string]any{"source": src, "type": f.dataType}, "%s: i campi di tipo %s non si importano", src, f.dataType)
		}
		return f.key, nil
	case "new":
		f, err := p.ensureNewField(t.Key, t.Name, t.DataType, t.Multi)
		if err != nil {
			return "", err
		}
		return f.key, nil
	}
	return "", nil
}

// resolveNumbers: con la numerazione d'origine il numero viene dalla chiave (PROJ-123).
func (p *plan) resolveNumbers(ctx context.Context, tx pgx.Tx) error {
	if !p.keepNumbers {
		return nil
	}
	used := map[int64]string{}
	if !p.space.isNew {
		rows, err := importsql.New(tx).ListSpaceNumbers(ctx, p.space.id)
		if err != nil {
			return err
		}
		for _, r := range rows {
			k := r.SourceKey
			if k == "" {
				k = p.space.key + "-" + strconv.FormatInt(*r.Number, 10)
			}
			used[*r.Number] = k
		}
	}
	for _, pi := range p.issues {
		if pi.existing {
			continue
		}
		m := keyLikeRe.FindStringSubmatch(pi.src.Key)
		if m == nil || !strings.EqualFold(m[1], p.space.key) {
			continue
		}
		n, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil || n <= 0 {
			continue
		}
		if prev, dup := used[n]; dup {
			p.addWarning(pi.src, "key", "numero %d già usato da %s: riceve un numero nuovo", n, prev)
			continue
		}
		used[n] = pi.src.Key
		pi.number = n
	}
	return nil
}

// order mette i genitori prima dei figli (la chiave esterna parent_id si controlla a ogni
// istruzione) e, a pari profondità, segue l'ordine del file.
func (p *plan) order() {
	for _, pi := range p.issues {
		d := 0
		for j := pi.parent; j >= 0 && d < 50; j = p.issues[j].parent {
			d++
		}
		pi.depth = d
	}
	idx := make([]int, len(p.issues))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return p.issues[idx[a]].depth < p.issues[idx[b]].depth })
	pos := make([]int, len(idx))
	out := make([]*pIssue, len(idx))
	for newPos, old := range idx {
		pos[old] = newPos
		out[newPos] = p.issues[old]
	}
	for _, pi := range out {
		if pi.parent >= 0 {
			pi.parent = pos[pi.parent]
		}
	}
	for i := range p.links {
		if p.links[i].source >= 0 {
			p.links[i].source = pos[p.links[i].source]
		}
		if p.links[i].target >= 0 {
			p.links[i].target = pos[p.links[i].target]
		}
	}
	p.issues = out
}
