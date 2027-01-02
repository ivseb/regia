package search

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/fields"
)

// Campi del linguaggio di query: di sistema (colonne di elements e tabelle del motore),
// offerti dai moduli (QueryField) e personalizzati (field_defs, per chiave o alias).
// I nomi di sistema hanno la precedenza su quelli personalizzati.

// Tipi di valore dei campi di query.
const (
	qkType    = "type"    // tipo di elemento
	qkState   = "state"   // fase del processo
	qkSpace   = "space"   // spazio
	qkMember  = "member"  // persona (anche "me")
	qkKey     = "key"     // chiave leggibile DEM-12
	qkNumber  = "number"  // numero
	qkDate    = "date"    // data
	qkElement = "element" // riferimento a un elemento (genitore)
	qkWatch   = "watch"   // elementi seguiti da una persona
	qkText    = "text"    // testo
	qkBool    = "bool"    // sì / no
	qkEnum    = "enum"    // opzione di un elenco
	qkRef     = "ref"     // riferimento di un modulo (team, applicazione, asset, richiesta)
	qkGroup   = "group"   // gruppo (campi personalizzati)
)

// QueryField registra un campo di query di un modulo.
func (s *Service) QueryField(f core.QueryField) { s.ModuleQueryFields = append(s.ModuleQueryFields, f) }

type sysField struct {
	key, label string
	names      []string
	kind       string
	col        string // colonna di elements
	nullable   bool
	sortable   bool
	asc        bool // direzione predefinita dell'ordinamento
	indexed    bool // il filtro si risolve in id con un indice
}

var sysFields = []sysField{
	{key: "type", names: []string{"tipo", "type"}, label: "Tipo di elemento", kind: qkType, col: "e.type_id"},
	{key: "state", names: []string{"fase", "stato", "state", "status", "phase"}, label: "Fase del processo (anche aperta, chiusa)", kind: qkState, col: "e.state_id", nullable: true, sortable: true, asc: true},
	{key: "space", names: []string{"spazio", "space", "progetto", "project"}, label: "Spazio", kind: qkSpace, col: "e.space_id"},
	{key: "key", names: []string{"chiave", "key"}, label: "Chiave, es. DEM-12 o DEM-1..DEM-50", kind: qkKey, col: refSortExpr, sortable: true, indexed: true},
	{key: "number", names: []string{"numero", "number", "id"}, label: "Numero della chiave, es. 12", kind: qkNumber, col: refNumberExpr, sortable: true, indexed: true},
	{key: "title", names: []string{"titolo", "title"}, label: "Titolo (solo per ordinare: per cercare usa il testo libero)", kind: qkText, col: "e.title", sortable: true, asc: true},
	{key: "assignee", names: []string{"assegnatario", "assegnato", "assignee"}, label: "Assegnatario (anche me)", kind: qkMember, col: "e.assignee_id", nullable: true, indexed: true},
	{key: "reporter", names: []string{"segnalatore", "autore", "reporter", "author"}, label: "Chi l'ha aperta (anche me)", kind: qkMember, col: "e.reporter_id", nullable: true, indexed: true},
	{key: "parent", names: []string{"genitore", "parent"}, label: "Elemento genitore, es. DEM-12", kind: qkElement, col: "e.parent_id", nullable: true, indexed: true},
	{key: "updated", names: []string{"aggiornata", "aggiornato", "aggiornamento", "updated"}, label: "Ultimo aggiornamento", kind: qkDate, col: "e.updated_at", sortable: true, indexed: true},
	{key: "created", names: []string{"creata", "creato", "creazione", "created"}, label: "Creazione", kind: qkDate, col: "e.created_at", sortable: true, indexed: true},
	{key: "resolved", names: []string{"risolta", "risolto", "chiusura", "resolved"}, label: "Chiusura", kind: qkDate, col: "e.resolved_at", nullable: true, sortable: true, indexed: true},
	{key: "start", names: []string{"inizio", "start"}, label: "Inizio pianificato", kind: qkDate, col: "e.start_at", nullable: true, sortable: true, asc: true, indexed: true},
	{key: "end", names: []string{"fine", "end"}, label: "Fine pianificata", kind: qkDate, col: "e.due_at", nullable: true, sortable: true, asc: true, indexed: true},
	{key: "watched", names: []string{"osservati", "osservata", "osservato", "seguiti", "seguita", "seguito", "watched", "watching"}, label: "Elementi che una persona segue (osservati: me)", kind: qkWatch},
}

// customField è un campo personalizzato del tenant.
type customField struct {
	ID, Key, Name, DataType string
	OptionSetID             *string
	Aliases                 []string
	Multi                   bool
	Settings                fields.FieldSettings
}

// qkind dice come si filtra un campo personalizzato; "" = non filtrabile.
func (c customField) qkind() string {
	switch c.DataType {
	case "string", "text", "url":
		return qkText
	case "integer", "decimal", "money", "duration":
		return qkNumber
	case "boolean":
		return qkBool
	case "computed":
		// La tabella dà un nome (testo), la percentuale un numero.
		if c.Settings.Formula != nil && c.Settings.Formula.Kind == "percent" {
			return qkNumber
		}
		return qkText
	case "date", "datetime":
		return qkDate
	case "enum", "state", "version":
		return qkEnum
	case "member":
		return qkMember
	case "group":
		return qkGroup
	case "element":
		return qkElement
	}
	return ""
}

// col è la colonna di element_values con il valore.
func (c customField) col() string {
	switch c.qkind() {
	case qkNumber, qkBool:
		return "v_num"
	case qkDate:
		return "v_ts"
	case qkEnum, qkMember, qkGroup, qkElement:
		return "v_ref"
	}
	return "v_text"
}

// qfield è un campo risolto per nome.
type qfield struct {
	key    string   // canonico
	name   string   // nome principale da proporre: porta sempre a questo campo (catalog.settleNames)
	names  []string // tutti i nomi che portano a questo campo, in minuscolo
	label  string
	kind   string
	sys    *sysField
	mod    *core.QueryField
	custom *customField
}

func (f *qfield) sortable() bool {
	switch {
	case f.sys != nil:
		return f.sys.sortable
	case f.custom != nil:
		k := f.custom.qkind()
		return k == qkNumber || k == qkDate || k == qkText || k == qkBool || k == qkEnum
	case f.mod != nil:
		// I riferimenti di un modulo (team, applicazione…) si confrontano per identificativo: non hanno un ordine.
		return f.mod.Kind == qkDate
	}
	return false
}

// sortsAscending è la direzione quando la query non la dice: testi, elenchi e scadenze dal primo, il resto dal
// valore più alto o più recente.
func (f *qfield) sortsAscending() bool {
	switch {
	case f.sys != nil:
		return f.sys.asc
	case f.custom != nil:
		return f.custom.qkind() == qkText || f.custom.qkind() == qkEnum
	}
	return f.mod != nil
}

func (f *qfield) nullable() bool { return f.sys == nil || f.sys.nullable }

// catalog sono i campi disponibili nel tenant, per nome in minuscolo.
type catalog struct {
	fields []*qfield // nell'ordine di proposta: sistema, moduli, personalizzati
	byName map[string]*qfield
}

func (c *catalog) lookup(name string) *qfield {
	return c.byName[strings.ToLower(strings.TrimSpace(name))]
}

// customNamePrefix apre il nome di riserva di un campo personalizzato la cui chiave è già il nome di un altro
// campo: un «scadenza» creato dall'organizzazione si interroga come «campo_scadenza».
const customNamePrefix = "campo_"

// settleNames lascia a ogni campo solo i nomi che portano davvero a lui. Un campo personalizzato rimasto senza
// nomi ne riceve uno di riserva: altrimenti tabella e filtri userebbero, con il suo nome, il campo di un altro.
func (c *catalog) settleNames(all map[*qfield][]string) {
	for _, f := range c.fields {
		for _, n := range all[f] {
			if n = strings.ToLower(n); c.byName[n] == f {
				f.names = append(f.names, n)
			}
		}
		if f.custom != nil && !slices.Contains(f.names, strings.ToLower(f.key)) {
			n := customNamePrefix + strings.ToLower(f.key)
			for c.byName[n] != nil {
				n = customNamePrefix + n
			}
			c.byName[n] = f
			f.names = append([]string{n}, f.names...)
		}
		f.name = f.key
		if len(f.names) > 0 {
			f.name = f.names[0]
		}
	}
}

func (s *Service) catalog(ctx context.Context, tx pgx.Tx) (*catalog, error) {
	c := &catalog{byName: map[string]*qfield{}}
	// soft: nomi secondari dei campi dei moduli (per esempio «tag» per le etichette). Cedono
	// alla chiave di un campo personalizzato del tenant, che altrimenti non si potrebbe più
	// interrogare dopo l'arrivo di un nuovo campo di modulo con lo stesso nome.
	soft := map[string]bool{}
	all := map[*qfield][]string{}
	add := func(f *qfield, names []string) {
		c.fields = append(c.fields, f)
		all[f] = names
		for i, n := range names {
			n = strings.ToLower(n)
			_, taken := c.byName[n]
			if !taken || (soft[n] && f.custom != nil && i == 0) {
				c.byName[n] = f
				soft[n] = f.mod != nil && i > 0
			}
		}
	}
	for i := range sysFields {
		sf := &sysFields[i]
		add(&qfield{key: sf.key, label: sf.label, kind: sf.kind, sys: sf}, sf.names)
	}
	for i := range s.ModuleQueryFields {
		mf := &s.ModuleQueryFields[i]
		add(&qfield{key: mf.Key, label: mf.Label, kind: mf.Kind, mod: mf}, mf.Names)
	}
	rows, err := tx.Query(ctx, `select id::text, key, name, data_type, option_set_id::text, aliases, is_multi, settings from field_defs order by key`)
	if err != nil {
		return nil, err
	}
	defs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (customField, error) {
		var c customField
		var settings []byte
		err := r.Scan(&c.ID, &c.Key, &c.Name, &c.DataType, &c.OptionSetID, &c.Aliases, &c.Multi, &settings)
		if len(settings) > 0 {
			_ = json.Unmarshal(settings, &c.Settings)
		}
		return c, err
	})
	if err != nil {
		return nil, err
	}
	for i := range defs {
		cf := &defs[i]
		k := cf.qkind()
		if k == "" {
			continue
		}
		names := append([]string{cf.Key}, cf.Aliases...)
		add(&qfield{key: cf.Key, label: cf.Name, kind: k, custom: cf}, names)
	}
	c.settleNames(all)
	return c, nil
}

// FieldInfo descrive un campo per l'interfaccia (colonne della tabella, autocompletamento).
type FieldInfo struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`  // nome da usare nella query
	Names    []string `json:"names"` // tutti i nomi che portano a questo campo, in minuscolo
	Label    string   `json:"label"` // descrizione
	Kind     string   `json:"kind"`
	Source   string   `json:"source"` // system | module | custom
	DataType string   `json:"data_type,omitempty"`
	// Sortable: «ordina per» accetta il campo; l'interfaccia rende cliccabili solo queste intestazioni.
	Sortable bool `json:"sortable"`
	// SortAsc: il verso quando la query non lo dice.
	SortAsc bool `json:"sort_asc,omitempty"`
	// Nullable: il valore può mancare, quindi hanno senso «vuoto» e «presente».
	Nullable bool         `json:"nullable,omitempty"`
	Multi    bool         `json:"multi,omitempty"`
	Options  []OptionInfo `json:"options,omitempty"`
	// Types: tipi a cui il campo si applica (assente = tutti i tipi).
	Types []string `json:"types,omitempty"`
}

// OptionInfo è un'opzione di un campo a elenco; Color è un token del tema (o vuoto).
type OptionInfo struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
}

// QueryFields elenca i campi interrogabili del tenant, con le opzioni degli elenchi.
func (s *Service) QueryFields(ctx context.Context, tx pgx.Tx) ([]FieldInfo, error) {
	c, err := s.catalog(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select option_set_id::text, id::text, name, coalesce(color, '') from options where not archived order by option_set_id, ordinal, lower(name)`)
	if err != nil {
		return nil, err
	}
	opts := map[string][]OptionInfo{}
	for rows.Next() {
		var set string
		var o OptionInfo
		if err := rows.Scan(&set, &o.ID, &o.Name, &o.Color); err != nil {
			rows.Close()
			return nil, err
		}
		opts[set] = append(opts[set], o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Tipi a cui è associato ciascun campo personalizzato.
	trows, err := tx.Query(ctx, `select f.key, t.key from type_fields tf
		join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
		join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id
		where tf.space_id is null order by f.key, t.key`)
	if err != nil {
		return nil, err
	}
	fieldTypes := map[string][]string{}
	for trows.Next() {
		var fk, tk string
		if err := trows.Scan(&fk, &tk); err != nil {
			trows.Close()
			return nil, err
		}
		fieldTypes[fk] = append(fieldTypes[fk], tk)
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return nil, err
	}
	out := make([]FieldInfo, 0, len(c.fields))
	for _, f := range c.fields {
		fi := FieldInfo{Key: f.key, Name: f.name, Names: f.names, Label: f.label, Kind: f.kind, Sortable: f.sortable(), Nullable: f.nullable()}
		fi.SortAsc = fi.Sortable && f.sortsAscending()
		switch {
		case f.sys != nil:
			fi.Source = "system"
		case f.mod != nil:
			fi.Source, fi.Types = "module", f.mod.Types
		default:
			fi.Source, fi.DataType, fi.Multi = "custom", f.custom.DataType, f.custom.Multi
			fi.Types = fieldTypes[f.key]
			if f.custom.OptionSetID != nil {
				fi.Options = opts[*f.custom.OptionSetID]
			}
		}
		out = append(out, fi)
	}
	return out, nil
}
