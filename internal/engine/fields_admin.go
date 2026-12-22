package engine

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Amministrazione dei campi personalizzati (Configurazione → Campi): definizioni, insiemi
// di valori, associazioni ai tipi di elemento, archiviazione, export e import in JSON.
// Serve fields.admin (ruolo di sistema "Amministratore dei campi") oppure tenant.admin.
// Ogni modifica lascia una voce nell'audit.

// PermFieldsAdmin è il permesso dell'amministratore dei campi.
const PermFieldsAdmin = "fields.admin"

// FieldsBundleFormat identifica il formato di export e import della configurazione dei campi.
const FieldsBundleFormat = "regia.fields/v1"

func requireFieldsAdmin(a Actor) error {
	if a.Has(PermFieldsAdmin) || a.Has("tenant.admin") {
		return nil
	}
	return ErrForbidden
}

// FieldDataTypes sono i tipi di dato che si possono scegliere (state è riservato al ciclo di vita).
var FieldDataTypes = []string{"string", "text", "integer", "decimal", "boolean", "date", "datetime", "duration",
	"money", "url", "enum", "version", "member", "group", "element", "computed"}

// multiTypes: i tipi che ammettono più valori.
var multiTypes = []string{"string", "url", "enum", "version", "member", "group", "element"}

// OptionColors sono i token del tema ammessi come colore di un'opzione.
var OptionColors = []string{"", "accent", "ok", "flag", "danger", "muted", "fg"}

var (
	fieldKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	aliasRe    = regexp.MustCompile(`^\p{Ll}[\p{Ll}\p{N}_]{0,62}$`)
)

func choiceType(dt string) bool { return dt == "enum" || dt == "version" }

// FieldAssoc è l'associazione di un campo a un tipo di elemento.
type FieldAssoc struct {
	Type         string `json:"type"`
	TypeName     string `json:"type_name,omitempty"`
	Required     bool   `json:"required"`
	RequiredFrom string `json:"required_from,omitempty"`
	// EditableUntil: fase fino a cui il campo si modifica; dopo è bloccato (fields_blocks.go).
	EditableUntil string `json:"editable_until,omitempty"`
	VisibleWhen   string `json:"visible_when,omitempty"`
	Section       string `json:"section,omitempty"`
	Ordinal       int    `json:"ordinal"`
	// Problem: avviso, es. la fase "obbligatorio da" non esiste più nel processo corrente.
	Problem string `json:"problem,omitempty"`
}

// FieldConfig è un campo come lo vede l'amministratore.
type FieldConfig struct {
	ID          string        `json:"id"`
	Key         string        `json:"key"`
	Name        string        `json:"name"`
	DataType    string        `json:"data_type"`
	Multi       bool          `json:"multi"`
	Help        string        `json:"help"`
	Default     any           `json:"default"`
	Settings    FieldSettings `json:"settings"`
	Aliases     []string      `json:"aliases"`
	Archived    bool          `json:"archived"`
	System      bool          `json:"system"`
	OptionSetID *string       `json:"option_set_id"`
	OptionSet   string        `json:"option_set,omitempty"`
	// SharedWith: altri campi che usano lo stesso insieme di valori.
	SharedWith []string     `json:"shared_with,omitempty"`
	Options    []OptionView `json:"options,omitempty"`
	Types      []FieldAssoc `json:"types"`
	InUse      bool         `json:"in_use"`
	// Elements: elementi con un valore (solo nel dettaglio del campo).
	Elements  int64     `json:"elements"`
	UpdatedAt time.Time `json:"updated_at"`
}

// OptionInput è un'opzione nell'editor dell'insieme di valori (senza ID = nuova).
type OptionInput struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name"`
	Color    string `json:"color,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	// Labels: nome per lingua (lingua → nome); vuoto = segue il nome.
	Labels map[string]string `json:"labels,omitempty"`
}

// FieldInput crea o modifica un campo. Nella modifica contano solo i valori presenti.
type FieldInput struct {
	Key      *string         `json:"key"`
	Name     *string         `json:"name"`
	DataType string          `json:"data_type"`
	Multi    *bool           `json:"multi"`
	Help     *string         `json:"help"`
	Default  json.RawMessage `json:"default"`
	Settings *FieldSettings  `json:"settings"`
	Aliases  *[]string       `json:"aliases"`
	Archived *bool           `json:"archived"`
	// Solo alla creazione dei campi a scelta: insieme esistente da condividere, oppure
	// le opzioni del nuovo insieme.
	OptionSetID *string       `json:"option_set_id"`
	Options     []OptionInput `json:"options"`
}

// AssocInput associa un campo a un tipo (o ne cambia le regole).
type AssocInput struct {
	Required     bool   `json:"required"`
	RequiredFrom string `json:"required_from"`
	// EditableUntil: fase fino a cui il campo si modifica ("" = sempre); assente = resta com'è.
	EditableUntil *string `json:"editable_until"`
	VisibleWhen   string  `json:"visible_when"`
	Section       string  `json:"section"`
	Ordinal       *int    `json:"ordinal"`
}

type fieldRow struct {
	id, key, name, dataType string
	multi, system, archived bool
	optionSetID             *string
	settings                FieldSettings
}

func loadFieldRow(ctx context.Context, tx pgx.Tx, ref string, lock bool) (*fieldRow, error) {
	q := fieldsql.New(tx)
	ref = strings.TrimSpace(ref)
	var r fieldsql.FieldDefByRefRow
	var err error
	if lock {
		var locked fieldsql.FieldDefByRefForUpdateRow
		locked, err = q.FieldDefByRefForUpdate(ctx, ref)
		r = fieldsql.FieldDefByRefRow(locked)
	} else {
		r, err = q.FieldDefByRef(ctx, ref)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	f := &fieldRow{id: r.ID, key: r.Key, name: r.Name, dataType: r.DataType, multi: r.IsMulti, system: r.IsSystem,
		archived: r.Archived, optionSetID: r.OptionSetID}
	_ = json.Unmarshal(r.Settings, &f.settings)
	return f, nil
}

func (f *fieldRow) def() FieldDef {
	return FieldDef{ID: f.id, Key: f.key, Name: f.name, DataType: f.dataType, Multi: f.multi, OptionSetID: f.optionSetID, Settings: f.settings}
}

func fieldInUse(ctx context.Context, tx pgx.Tx, fieldID string) (bool, error) {
	return fieldsql.New(tx).FieldHasValues(ctx, fieldID)
}

func auditField(ctx context.Context, tx pgx.Tx, actor Actor, action, fieldID string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "field", EntityID: fieldID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// ListFields elenca i campi del tenant con opzioni, associazioni e uso.
func (s *Service) ListFields(ctx context.Context, tx pgx.Tx, actor Actor) ([]FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	return s.fieldConfigs(ctx, tx, "")
}

// GetField restituisce un campo (per id o chiave) con il numero di elementi che lo usano.
func (s *Service) GetField(ctx context.Context, tx pgx.Tx, actor Actor, ref string) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	f, err := loadFieldRow(ctx, tx, ref, false)
	if err != nil {
		return nil, err
	}
	list, err := s.fieldConfigs(ctx, tx, f.id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	out := list[0]
	if out.Elements, err = fieldsql.New(tx).CountFieldElements(ctx, f.id); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) fieldConfigs(ctx context.Context, tx pgx.Tx, onlyID string) ([]FieldConfig, error) {
	q := fieldsql.New(tx)
	rows, err := q.ListFieldConfigs(ctx, onlyID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return []FieldConfig{}, nil
	}
	list := make([]FieldConfig, len(rows))
	for i, r := range rows {
		c := FieldConfig{ID: r.ID, Key: r.Key, Name: r.Name, DataType: r.DataType, Multi: r.IsMulti, Help: r.Help,
			Aliases: r.Aliases, Archived: r.Archived, System: r.IsSystem, OptionSetID: r.OptionSetID, OptionSet: r.OptionSetName,
			UpdatedAt: r.UpdatedAt, InUse: r.InUse, Types: []FieldAssoc{}}
		if len(r.DefaultValue) > 0 {
			_ = json.Unmarshal(r.DefaultValue, &c.Default)
		}
		_ = json.Unmarshal(r.Settings, &c.Settings)
		list[i] = c
	}
	if err := s.attachFieldOptions(ctx, tx, list); err != nil {
		return nil, err
	}
	if err := attachFieldAssociations(ctx, tx, list, onlyID); err != nil {
		return nil, err
	}
	return list, nil
}

// attachFieldOptions aggiunge a ogni campo a scelta le opzioni e gli altri campi che usano lo stesso
// insieme di valori (anche fuori dal filtro).
func (s *Service) attachFieldOptions(ctx context.Context, tx pgx.Tx, list []FieldConfig) error {
	var sets []string
	for i := range list {
		if list[i].OptionSetID != nil {
			sets = append(sets, *list[i].OptionSetID)
		}
	}
	bySet := map[string][]string{}
	if len(sets) > 0 {
		keys, err := fieldsql.New(tx).FieldKeysOfSets(ctx, sets)
		if err != nil {
			return err
		}
		for _, k := range keys {
			bySet[k.OptionSetID] = append(bySet[k.OptionSetID], k.Key)
		}
	}
	opts, err := optionsOf(ctx, tx, sets)
	if err != nil {
		return err
	}
	for i := range list {
		c := &list[i]
		if c.OptionSetID == nil {
			continue
		}
		c.Options = opts[*c.OptionSetID]
		for _, k := range bySet[*c.OptionSetID] {
			if k != c.Key {
				c.SharedWith = append(c.SharedWith, k)
			}
		}
	}
	return nil
}

// attachFieldAssociations aggiunge a ogni campo i tipi a cui è associato, con il controllo delle fasi
// «obbligatorio da» e «modificabile fino a» sul processo corrente.
func attachFieldAssociations(ctx context.Context, tx pgx.Tx, list []FieldConfig, onlyID string) error {
	byID := map[string]*FieldConfig{}
	for i := range list {
		byID[list[i].ID] = &list[i]
	}
	assocs, err := fieldsql.New(tx).ListFieldAssociations(ctx, onlyID)
	if err != nil {
		return err
	}
	types := map[string]*TypeInfo{}
	for _, x := range assocs {
		c, ok := byID[x.FieldID]
		if !ok {
			continue
		}
		a := FieldAssoc{Type: x.Key, TypeName: x.Name, Required: x.Required, RequiredFrom: x.RequiredFrom,
			EditableUntil: x.EditableUntil, VisibleWhen: x.VisibleWhen, Section: x.Section, Ordinal: int(x.Ordinal)}
		if a.RequiredFrom != "" || a.EditableUntil != "" {
			t, ok := types[x.TypeID]
			if !ok {
				if t, err = loadTypeByID(ctx, tx, x.TypeID); err != nil {
					return err
				}
				types[x.TypeID] = t
			}
			a.Problem = assocProblem(t, a)
		}
		c.Types = append(c.Types, a)
	}
	return nil
}

// assocProblem dice se una fase dell'associazione non è più nel percorso principale del processo.
func assocProblem(t *TypeInfo, a FieldAssoc) string {
	if len(t.States) == 0 {
		return ""
	}
	if a.RequiredFrom != "" && mainPathIndex(t.States, a.RequiredFrom) < 0 {
		return "la fase «" + a.RequiredFrom + "» non è nel percorso principale del processo corrente: l'obbligo non si applica"
	}
	if a.EditableUntil != "" && mainPathIndex(t.States, a.EditableUntil) < 0 {
		return "la fase «" + a.EditableUntil + "» non è nel percorso principale del processo corrente: il blocco non si applica"
	}
	return ""
}

// validateFieldInput controlla nome, alias e vincoli; restituisce le impostazioni pulite.
func validateSettings(ctx context.Context, tx pgx.Tx, dataType, key string, in FieldSettings) (FieldSettings, error) {
	out := FieldSettings{}
	var err error
	switch dataType {
	case "element":
		err = settingsElementTypes(ctx, tx, in, &out)
	case "member":
		err = settingsMemberGroup(ctx, tx, in, &out)
	case "group":
		err = settingsGroups(ctx, tx, in, &out)
	case "money":
		err = settingsCurrency(in, &out)
	}
	if err != nil {
		return out, err
	}
	if dataType == "computed" {
		f, err := validateFormula(ctx, tx, key, in.Formula)
		if err != nil {
			return out, err
		}
		out.Formula = f
	}
	if err := settingsRange(dataType, in, &out); err != nil {
		return out, err
	}
	if dataType == "text" {
		out.Markdown = in.Markdown
	}
	if dataType == "duration" && in.HoursPerDay != 0 {
		if in.HoursPerDay < 1 || in.HoursPerDay > 24 {
			return out, OutOfRange("settings.hours_per_day", 1, 24, "ore per giornata tra 1 e 24")
		}
		out.HoursPerDay = in.HoursPerDay
	}
	return out, nil
}

// settingsElementTypes verifica che i tipi ammessi per un campo elemento esistano.
func settingsElementTypes(ctx context.Context, tx pgx.Tx, in FieldSettings, out *FieldSettings) error {
	for _, k := range in.Types {
		k = strings.TrimSpace(k)
		if k == "" || slices.Contains(out.Types, k) {
			continue
		}
		ok, err := fieldsql.New(tx).ElementTypeKeyExists(ctx, k)
		if err != nil {
			return err
		}
		if !ok {
			return NotFound("settings.types", "type", "tipo di elemento %q inesistente", k)
		}
		out.Types = append(out.Types, k)
	}
	return nil
}

// settingsMemberGroup risolve il gruppo a cui limitare un campo membro.
func settingsMemberGroup(ctx context.Context, tx pgx.Tx, in FieldSettings, out *FieldSettings) error {
	if g := strings.TrimSpace(in.Group); g != "" {
		name, err := fieldsql.New(tx).GroupNameMatching(ctx, g)
		if err != nil {
			return NotFound("settings.group", "group", "gruppo %q inesistente", g)
		}
		out.Group = name
	}
	return nil
}

// settingsGroups risolve i gruppi ammessi per un campo gruppo.
func settingsGroups(ctx context.Context, tx pgx.Tx, in FieldSettings, out *FieldSettings) error {
	for _, g := range in.Groups {
		g = strings.TrimSpace(g)
		if g == "" {
			continue
		}
		name, err := fieldsql.New(tx).GroupNameMatching(ctx, g)
		if err != nil {
			return NotFound("settings.groups", "group", "gruppo %q inesistente", g)
		}
		if !slices.Contains(out.Groups, name) {
			out.Groups = append(out.Groups, name)
		}
	}
	return nil
}

// settingsCurrency controlla il codice di valuta predefinito di un campo importo.
func settingsCurrency(in FieldSettings, out *FieldSettings) error {
	if c := strings.ToUpper(strings.TrimSpace(in.Currency)); c != "" {
		if !currencyRe.MatchString(c) {
			return InvalidValue("settings.currency", "valuta non valida: codice ISO 4217 di tre lettere (es. EUR)")
		}
		out.Currency = c
	}
	return nil
}

// settingsRange copia minimo e massimo dei campi numerici controllandone la coerenza.
func settingsRange(dataType string, in FieldSettings, out *FieldSettings) error {
	switch dataType {
	case "integer", "decimal", "money", "duration":
		out.Min, out.Max = in.Min, in.Max
		if out.Min != nil && out.Max != nil && *out.Min > *out.Max {
			return invalid("settings.max", "il massimo è minore del minimo")
		}
	}
	return nil
}

func cleanName(field, s string, max int) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", invalidCode("validation.name_required", field, "il nome è obbligatorio")
	}
	if utf8.RuneCountInString(s) > max {
		return "", invalid(field, "massimo %d caratteri", max)
	}
	return s, nil
}

// validateAliases: nomi alternativi per le query e le condizioni, unici nel tenant.
func validateAliases(ctx context.Context, tx pgx.Tx, fieldID, key string, in []string) ([]string, error) {
	out := []string{}
	for _, a := range in {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" || a == key || slices.Contains(out, a) {
			continue
		}
		if !aliasRe.MatchString(a) {
			return nil, InvalidValue("aliases", "alias %q non valido: lettere minuscole, cifre e _, inizia con una lettera", a)
		}
		taken, err := fieldsql.New(tx).FieldAliasOwner(ctx, fieldsql.FieldAliasOwnerParams{FieldID: fieldID, Alias: a})
		if err == nil {
			return nil, Duplicate("aliases", "l'alias %q è già usato dal campo «%s»", a, taken)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		out = append(out, a)
	}
	if len(out) > 10 {
		return nil, invalid("aliases", "al massimo 10 alias")
	}
	return out, nil
}

// normalizeDefault porta il valore predefinito nella forma salvata (es. opzione per id).
func normalizeDefault(ctx context.Context, tx pgx.Tx, d FieldDef, raw json.RawMessage) (any, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, InvalidValue("default", "valore predefinito non valido")
	}
	if isEmptyValue(v) {
		return nil, nil
	}
	d.Key = "default"
	out, _, err := normalize(ctx, tx, []FieldDef{d}, nil, map[string]any{"default": v}, true)
	if err != nil {
		return nil, err
	}
	return out["default"], nil
}

func validColor(c string) bool { return slices.Contains(OptionColors, c) }

func cleanOptions(in []OptionInput) ([]OptionInput, error) {
	seen := map[string]bool{}
	out := make([]OptionInput, 0, len(in))
	for _, o := range in {
		name, err := cleanName("options", o.Name, 100)
		if err != nil {
			return nil, TooLong("options", 100, "ogni opzione ha un nome (massimo 100 caratteri)")
		}
		if seen[strings.ToLower(name)] {
			return nil, invalid("options", "opzione %q ripetuta", name)
		}
		seen[strings.ToLower(name)] = true
		if !validColor(o.Color) {
			return nil, InvalidValue("options", "colore %q non ammesso (accent, ok, flag, danger, muted, fg)", o.Color)
		}
		lb, err := CleanLabels("options", o.Labels, 100)
		if err != nil {
			return nil, err
		}
		o.Name = name
		o.Labels = lb
		out = append(out, o)
	}
	if len(out) > 500 {
		return nil, invalid("options", "al massimo 500 opzioni")
	}
	return out, nil
}

// validateNewFieldHead controlla chiave, nome, tipo di dato e molteplicità di un campo nuovo.
func validateNewFieldHead(ctx context.Context, q *fieldsql.Queries, in FieldInput) (key, name string, multi bool, err error) {
	if in.Key != nil {
		key = strings.TrimSpace(*in.Key)
	}
	if !fieldKeyRe.MatchString(key) {
		return "", "", false, InvalidValue("key", "chiave non valida: lettere minuscole senza accenti, cifre e _, inizia con una lettera (es. data_go_live)")
	}
	taken, err := q.FieldKeyTaken(ctx, key)
	if err != nil {
		return "", "", false, err
	}
	if taken {
		return "", "", false, Duplicate("key", "la chiave %q è già usata da un altro campo", key)
	}
	if in.Name != nil {
		name = *in.Name
	}
	name, err = cleanName("name", name, 200)
	if err != nil {
		return "", "", false, err
	}
	if !slices.Contains(FieldDataTypes, in.DataType) {
		return "", "", false, InvalidValue("data_type", "tipo di dato %q non ammesso", in.DataType)
	}
	multi = in.Multi != nil && *in.Multi
	if multi && !slices.Contains(multiTypes, in.DataType) {
		return "", "", false, invalid("multi", "il tipo %s non ammette più valori", in.DataType)
	}
	return key, name, multi, nil
}

// validateNewFieldBody controlla impostazioni, alias e aiuto di un campo nuovo e ne assegna l'id.
func validateNewFieldBody(ctx context.Context, tx pgx.Tx, in *FieldInput, key string) (settings FieldSettings, id string, aliases []string, help string, err error) {
	if in.DataType == "computed" && in.Settings == nil {
		in.Settings = &FieldSettings{}
	}
	if in.DataType == "computed" && len(in.Default) > 0 && string(in.Default) != "null" {
		return settings, "", nil, "", invalidCode("validation.fields.computed_readonly", "default", "un campo calcolato non ha un valore predefinito")
	}
	if in.Settings != nil {
		if settings, err = validateSettings(ctx, tx, in.DataType, key, *in.Settings); err != nil {
			return settings, "", nil, "", err
		}
	}
	id = db.NewID()
	if in.Aliases != nil {
		if aliases, err = validateAliases(ctx, tx, id, key, *in.Aliases); err != nil {
			return settings, "", nil, "", err
		}
	}
	if aliases == nil {
		aliases = []string{}
	}
	if in.Help != nil {
		help = strings.TrimSpace(*in.Help)
		if utf8.RuneCountInString(help) > 1000 {
			return settings, "", nil, "", TooLong("help", 1000, "aiuto troppo lungo (massimo 1000 caratteri)")
		}
	}
	return settings, id, aliases, help, nil
}

// CreateField crea un campo (per i campi a scelta, con il suo insieme di valori o uno esistente).
func (s *Service) CreateField(ctx context.Context, tx pgx.Tx, actor Actor, in FieldInput) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	q := fieldsql.New(tx)
	key, name, multi, err := validateNewFieldHead(ctx, q, in)
	if err != nil {
		return nil, err
	}
	settings, id, aliases, help, err := validateNewFieldBody(ctx, tx, &in, key)
	if err != nil {
		return nil, err
	}
	var setID *string
	if choiceType(in.DataType) {
		if setID, err = createFieldOptionSet(ctx, q, in, name); err != nil {
			return nil, err
		}
	}
	rawSettings, _ := json.Marshal(settings)
	if err := q.InsertFieldDef(ctx, fieldsql.InsertFieldDefParams{ID: id, Key: key, Name: name, DataType: in.DataType, IsMulti: multi,
		OptionSetID: setID, Settings: rawSettings, Aliases: aliases, Help: help}); err != nil {
		return nil, err
	}
	d := FieldDef{ID: id, Key: key, Name: name, DataType: in.DataType, Multi: multi, OptionSetID: setID, Settings: settings}
	def, err := normalizeDefault(ctx, tx, d, in.Default)
	if err != nil {
		return nil, err
	}
	if def != nil {
		if err := q.SetFieldDefault(ctx, fieldsql.SetFieldDefaultParams{ID: id, DefaultValue: jsonBytes(def)}); err != nil {
			return nil, err
		}
	}
	if err := auditField(ctx, tx, actor, "field.create", id, fieldCreateAudit{Key: key, DataType: in.DataType, Multi: multi}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, id)
}

// createFieldOptionSet dà a un campo a scelta l'insieme di valori: quello esistente indicato oppure
// uno nuovo con le opzioni date.
func createFieldOptionSet(ctx context.Context, q *fieldsql.Queries, in FieldInput, name string) (*string, error) {
	kind := in.DataType
	if in.OptionSetID != nil && *in.OptionSetID != "" {
		k, err := q.OptionSetKind(ctx, *in.OptionSetID)
		if err != nil {
			return nil, NotFound("option_set_id", "", "insieme di valori inesistente")
		}
		if k != kind {
			return nil, invalid("option_set_id", "l'insieme di valori è di un altro genere (%s)", k)
		}
		return in.OptionSetID, nil
	}
	opts, err := cleanOptions(in.Options)
	if err != nil {
		return nil, err
	}
	sid := db.NewID()
	if err := q.InsertOptionSet(ctx, fieldsql.InsertOptionSetParams{ID: sid, Name: name, Kind: kind}); err != nil {
		return nil, err
	}
	for i, o := range opts {
		if err := q.InsertOption(ctx, fieldsql.InsertOptionParams{ID: db.NewID(), OptionSetID: sid, Name: o.Name, Color: o.Color,
			Ordinal: int32(i), Archived: o.Archived, Labels: labelsJSON(o.Labels)}); err != nil {
			return nil, err
		}
	}
	return &sid, nil
}

// updatedFieldKey calcola la chiave dopo l'aggiornamento e dice se è cambiata.
func updatedFieldKey(ctx context.Context, tx pgx.Tx, f *fieldRow, in FieldInput, used bool) (string, bool, error) {
	if in.Key == nil || strings.TrimSpace(*in.Key) == f.key {
		return f.key, false, nil
	}
	key := strings.TrimSpace(*in.Key)
	if used {
		return "", false, invalid("key", "la chiave non cambia su un campo con valori: aggiungi un alias")
	}
	if f.system {
		return "", false, invalid("key", "la chiave di un campo di sistema non cambia")
	}
	if !fieldKeyRe.MatchString(key) {
		return "", false, InvalidValue("key", "chiave non valida: lettere minuscole senza accenti, cifre e _")
	}
	taken, err := fieldsql.New(tx).FieldKeyTakenByOther(ctx, fieldsql.FieldKeyTakenByOtherParams{ID: f.id, Key: key})
	if err != nil {
		return "", false, err
	}
	if taken {
		return "", false, Duplicate("key", "la chiave %q è già usata da un altro campo", key)
	}
	return key, true, nil
}

// updatedFieldMulti calcola la molteplicità dopo l'aggiornamento e dice se è cambiata.
func updatedFieldMulti(f *fieldRow, in FieldInput, used bool) (bool, bool, error) {
	if in.Multi == nil || *in.Multi == f.multi {
		return f.multi, false, nil
	}
	if used {
		return false, false, invalid("multi", "la molteplicità non cambia su un campo con valori")
	}
	if *in.Multi && !slices.Contains(multiTypes, f.dataType) {
		return false, false, invalid("multi", "il tipo %s non ammette più valori", f.dataType)
	}
	return *in.Multi, true, nil
}

// archiveAction dà l'azione del registro per archiviare o ripristinare un campo.
func archiveAction(archived bool) string {
	if archived {
		return "field.archive"
	}
	return "field.restore"
}

// fieldCtx raccoglie i valori già calcolati di un campo in aggiornamento.
type fieldCtx struct {
	key      string
	multi    bool
	settings FieldSettings
}

// applyAliasesHelpDefault aggiunge all'aggiornamento alias, aiuto e predefinito, se presenti nell'ingresso.
func applyAliasesHelpDefault(ctx context.Context, tx pgx.Tx, f *fieldRow, in FieldInput, c fieldCtx, upd *fieldsql.UpdateFieldDefParams, changed *[]string) error {
	if in.Aliases != nil {
		aliases, err := validateAliases(ctx, tx, f.id, c.key, *in.Aliases)
		if err != nil {
			return err
		}
		upd.SetAliases, upd.Aliases = true, aliases
		*changed = append(*changed, "aliases")
	}
	if in.Help != nil {
		help := strings.TrimSpace(*in.Help)
		if utf8.RuneCountInString(help) > 1000 {
			return TooLong("help", 1000, "aiuto troppo lungo (massimo 1000 caratteri)")
		}
		upd.SetHelp, upd.Help = true, help
		*changed = append(*changed, "help")
	}
	if len(in.Default) > 0 {
		d := f.def()
		d.Key, d.Multi, d.Settings = c.key, c.multi, c.settings
		def, err := normalizeDefault(ctx, tx, d, in.Default)
		if err != nil {
			return err
		}
		upd.SetDefault, upd.DefaultValue = true, jsonBytes(def)
		*changed = append(*changed, "default")
	}
	return nil
}

// UpdateField modifica un campo. Su un campo in uso non cambiano chiave, tipo di dato e
// molteplicità (i valori salvati non si convertono): si aggiunge un alias o un campo nuovo.
func (s *Service) UpdateField(ctx context.Context, tx pgx.Tx, actor Actor, ref string, in FieldInput) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	f, err := loadFieldRow(ctx, tx, ref, true)
	if err != nil {
		return nil, err
	}
	used, err := fieldInUse(ctx, tx, f.id)
	if err != nil {
		return nil, err
	}
	changed := []string{}
	if in.DataType != "" && in.DataType != f.dataType {
		return nil, invalid("data_type", "il tipo di dato non cambia dopo la creazione: crea un nuovo campo")
	}
	key, keyChanged, err := updatedFieldKey(ctx, tx, f, in, used)
	if err != nil {
		return nil, err
	}
	if keyChanged {
		changed = append(changed, "key")
	}
	name := f.name
	if in.Name != nil {
		if name, err = cleanName("name", *in.Name, 200); err != nil {
			return nil, err
		}
		if name != f.name {
			changed = append(changed, "name")
		}
	}
	multi, multiChanged, err := updatedFieldMulti(f, in, used)
	if err != nil {
		return nil, err
	}
	if multiChanged {
		changed = append(changed, "multi")
	}
	settings := f.settings
	if in.Settings != nil {
		if settings, err = validateSettings(ctx, tx, f.dataType, key, *in.Settings); err != nil {
			return nil, err
		}
		changed = append(changed, "settings")
	}
	upd := fieldsql.UpdateFieldDefParams{ID: f.id, Key: key, Name: name, IsMulti: multi}
	upd.Settings, _ = json.Marshal(settings)
	if err := applyAliasesHelpDefault(ctx, tx, f, in, fieldCtx{key: key, multi: multi, settings: settings}, &upd, &changed); err != nil {
		return nil, err
	}
	action := "field.update"
	if in.Archived != nil && *in.Archived != f.archived {
		upd.SetArchived, upd.Archived = true, *in.Archived
		action = archiveAction(*in.Archived)
		changed = append(changed, "archived")
	}
	if err := fieldsql.New(tx).UpdateFieldDef(ctx, upd); err != nil {
		return nil, err
	}
	if err := auditField(ctx, tx, actor, action, f.id, fieldChangeAudit{Key: key, Changed: changed}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, f.id)
}

func itoa(n int) string { return strconv.Itoa(n) }

// DeleteField elimina un campo senza valori; un campo usato si archivia.
func (s *Service) DeleteField(ctx context.Context, tx pgx.Tx, actor Actor, ref string) error {
	if err := requireFieldsAdmin(actor); err != nil {
		return err
	}
	f, err := loadFieldRow(ctx, tx, ref, true)
	if err != nil {
		return err
	}
	if f.system {
		return invalid("field", "un campo di sistema non si elimina: archivialo")
	}
	q := fieldsql.New(tx)
	n, err := q.CountFieldElements(ctx, f.id)
	if err != nil {
		return err
	}
	if n > 0 {
		return invalid("field", "il campo ha valori in %d elementi: non si elimina, si archivia (i valori restano)", n)
	}
	if err := q.DeleteFieldDef(ctx, f.id); err != nil {
		return err
	}
	if f.optionSetID != nil {
		// L'insieme di valori se ne va con l'ultimo campo che lo usa (gli stati non sono qui).
		if err := q.DeleteUnusedOptionSet(ctx, *f.optionSetID); err != nil {
			return err
		}
	}
	return auditField(ctx, tx, actor, "field.delete", f.id, fieldKeyAudit{Key: f.key})
}

// SaveOptions salva l'elenco delle opzioni del campo nell'ordine dato: aggiorna quelle con
// ID, aggiunge le nuove; quelle tolte si eliminano se nessun elemento le usa, altrimenti si
// archiviano (i valori restano leggibili).
func (s *Service) SaveOptions(ctx context.Context, tx pgx.Tx, actor Actor, ref string, in []OptionInput) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	f, err := loadFieldRow(ctx, tx, ref, true)
	if err != nil {
		return nil, err
	}
	if f.optionSetID == nil {
		return nil, invalid("options", "il campo «%s» non è a scelta", f.name)
	}
	opts, err := cleanOptions(in)
	if err != nil {
		return nil, err
	}
	q := fieldsql.New(tx)
	existing, err := q.LockOptionIDsOfSet(ctx, *f.optionSetID)
	if err != nil {
		return nil, err
	}
	kept := map[string]bool{}
	for _, o := range opts {
		if o.ID != "" {
			if !slices.Contains(existing, o.ID) {
				return nil, invalid("options", "opzione %q non appartiene a questo campo", o.Name)
			}
			kept[o.ID] = true
		}
	}
	removed, archived, err := dropOptions(ctx, q, existing, kept, opts)
	if err != nil {
		return nil, err
	}
	// Prima si liberano i nomi delle opzioni da riscrivere (gli scambi di nome non violano
	// l'unicità), poi si scrivono nell'ordine dato.
	ids := make([]string, 0, len(kept))
	for id := range kept {
		ids = append(ids, id)
	}
	if err := q.ClearOptionNames(ctx, ids); err != nil {
		return nil, err
	}
	for i, o := range opts {
		if o.ID != "" {
			if err := q.UpdateOption(ctx, fieldsql.UpdateOptionParams{ID: o.ID, Name: o.Name, Color: o.Color, Ordinal: int32(i),
				Archived: o.Archived, Labels: labelsJSON(o.Labels)}); err != nil {
				return nil, err
			}
			continue
		}
		if err := q.InsertOption(ctx, fieldsql.InsertOptionParams{ID: db.NewID(), OptionSetID: *f.optionSetID, Name: o.Name,
			Color: o.Color, Ordinal: int32(i), Archived: o.Archived, Labels: labelsJSON(o.Labels)}); err != nil {
			return nil, err
		}
	}
	if err := auditField(ctx, tx, actor, "field.options", f.id, fieldOptionsAudit{Key: f.key, Options: len(opts),
		Removed: removed, Archived: archived}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, f.id)
}

// dropOptions toglie le opzioni che l'elenco nuovo non cita: quelle in uso si archiviano (i valori
// restano leggibili), le altre si eliminano. Restituisce quante di ciascun genere.
func dropOptions(ctx context.Context, q *fieldsql.Queries, existing []string, kept map[string]bool, opts []OptionInput) (removed, archived int, err error) {
	for _, id := range existing {
		if kept[id] {
			continue
		}
		usage, err := q.OptionUsage(ctx, id)
		if err != nil {
			return 0, 0, err
		}
		if !usage.Used {
			if err := q.DeleteOption(ctx, id); err != nil {
				return 0, 0, err
			}
			removed++
			continue
		}
		// Un'opzione usata non si elimina: resta archiviata, in fondo, e i valori restano leggibili.
		for _, o := range opts {
			if strings.EqualFold(o.Name, usage.Name) {
				return 0, 0, invalid("options", "«%s» è un'opzione usata che stai togliendo: tienila (anche archiviata) invece di crearne una nuova con lo stesso nome", usage.Name)
			}
		}
		if err := q.ArchiveOption(ctx, id); err != nil {
			return 0, 0, err
		}
		archived++
	}
	return removed, archived, nil
}

// validateAssocVisibleWhen normalizza e controlla la condizione di visibilità dell'associazione.
func validateAssocVisibleWhen(in *AssocInput) error {
	in.VisibleWhen = strings.TrimSpace(in.VisibleWhen)
	if in.VisibleWhen != "" {
		if _, err := ParseCondition(in.VisibleWhen); err != nil {
			return InvalidValue("visible_when", "condizione non valida: %v", err)
		}
		if len(in.VisibleWhen) > 2000 {
			return invalid("visible_when", "condizione troppo lunga")
		}
	}
	return nil
}

// validateAssocRequiredFrom controlla la fase da cui il campo è obbligatorio e ne fissa le maiuscole.
func validateAssocRequiredFrom(t *TypeInfo, in *AssocInput) error {
	in.RequiredFrom = strings.TrimSpace(in.RequiredFrom)
	if in.RequiredFrom == "" {
		return nil
	}
	idx := mainPathIndex(t.States, in.RequiredFrom)
	if idx < 0 {
		var names []string
		for _, st := range t.States {
			if !st.OffPath {
				names = append(names, st.Name)
			}
		}
		if len(names) == 0 {
			return invalid("required_from", "il tipo %s non ha fasi", t.Name)
		}
		return NotFound("required_from", "", "fase %q inesistente nel percorso del tipo (%s)", in.RequiredFrom, strings.Join(names, ", "))
	}
	for _, st := range t.States {
		if strings.EqualFold(st.Name, in.RequiredFrom) {
			in.RequiredFrom = st.Name // con le maiuscole del processo
		}
	}
	return nil
}

// AssociateField associa il campo a un tipo di elemento o ne cambia le regole.
func (s *Service) AssociateField(ctx context.Context, tx pgx.Tx, actor Actor, ref, typeKey string, in AssocInput) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	f, err := loadFieldRow(ctx, tx, ref, false)
	if err != nil {
		return nil, err
	}
	if f.archived {
		return nil, invalid("field", "il campo «%s» è archiviato: ripristinalo prima di associarlo", f.name)
	}
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return nil, err
	}
	if err := validateAssocVisibleWhen(&in); err != nil {
		return nil, err
	}
	if err := validateAssocRequiredFrom(t, &in); err != nil {
		return nil, err
	}
	section := strings.Join(strings.Fields(in.Section), " ")
	if utf8.RuneCountInString(section) > 60 {
		return nil, TooLong("section", 60, "sezione troppo lunga (massimo 60 caratteri)")
	}
	q := fieldsql.New(tx)
	assoc, err := q.TypeFieldAssociation(ctx, fieldsql.TypeFieldAssociationParams{TypeID: t.ID, FieldID: f.id})
	until := assoc.EditableUntil
	isNew := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !isNew {
		return nil, err
	}
	if in.EditableUntil != nil {
		if until, err = validLockPhase(t, "editable_until", *in.EditableUntil); err != nil {
			return nil, err
		}
	}
	var ordinal int32
	if in.Ordinal != nil {
		ordinal, err = sqlval.Int32(*in.Ordinal)
	} else if isNew {
		ordinal, err = q.NextTypeFieldOrdinal(ctx, t.ID)
	}
	if err != nil {
		return nil, err
	}
	rules := assocWrite{id: assoc.ID, typeID: t.ID, fieldID: f.id, ordinal: ordinal, until: until, section: section}
	if err := rules.save(ctx, q, in, isNew); err != nil {
		return nil, err
	}
	if err := auditField(ctx, tx, actor, "field.associate", f.id, fieldAssocAudit{Key: f.key, Type: t.Key, New: isNew,
		Required: in.Required, RequiredFrom: in.RequiredFrom, EditableUntil: until, VisibleWhen: in.VisibleWhen, Section: section}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, f.id)
}

// DissociateField toglie il campo da un tipo. I valori già salvati negli elementi restano
// (e restano cercabili): tornano visibili se il campo si riassocia.
func (s *Service) DissociateField(ctx context.Context, tx pgx.Tx, actor Actor, ref, typeKey string) (*FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	f, err := loadFieldRow(ctx, tx, ref, false)
	if err != nil {
		return nil, err
	}
	n, err := fieldsql.New(tx).DissociateTypeField(ctx, fieldsql.DissociateTypeFieldParams{TypeKey: typeKey, FieldID: f.id})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	if err := auditField(ctx, tx, actor, "field.dissociate", f.id, fieldDissociateAudit{Key: f.key, Type: typeKey}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, f.id)
}

// ReorderTypeFields fissa l'ordine dei campi di un tipo (chiavi nell'ordine voluto).
func (s *Service) ReorderTypeFields(ctx context.Context, tx pgx.Tx, actor Actor, typeKey string, keys []string) error {
	if err := requireFieldsAdmin(actor); err != nil {
		return err
	}
	t, err := LoadType(ctx, tx, typeKey)
	if err != nil {
		return err
	}
	q := fieldsql.New(tx)
	for i, k := range keys {
		n, err := q.ReorderTypeField(ctx, fieldsql.ReorderTypeFieldParams{TypeID: t.ID, Key: k, Ordinal: int32(i)})
		if err != nil {
			return err
		}
		if n == 0 {
			return invalid("fields", "il campo %q non è associato al tipo %s", k, t.Name)
		}
	}
	return auditType(ctx, tx, actor, "fields.reorder", t.ID, fieldReorderAudit{Type: t.Key, Fields: keys})
}

// FieldCatalog sono i dati per l'editor: tipi con le fasi, gruppi, valuta base.
type FieldCatalog struct {
	Types        []FieldCatalogType `json:"types"`
	Groups       []string           `json:"groups"`
	BaseCurrency string             `json:"base_currency"`
	DataTypes    []string           `json:"data_types"`
	MultiTypes   []string           `json:"multi_types"`
	Colors       []string           `json:"colors"`
	OptionSets   []CatalogSet       `json:"option_sets"`
}

// FieldCatalogType è un tipo di elemento con le fasi del processo corrente.
type FieldCatalogType struct {
	Key    string  `json:"key"`
	Name   string  `json:"name"`
	Module string  `json:"module"`
	Phases []State `json:"phases"`
}

// CatalogSet è un insieme di valori condivisibile tra campi a scelta.
type CatalogSet struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Fields int    `json:"fields"`
}

// FieldsCatalog restituisce i riferimenti per l'editor dei campi.
func (s *Service) FieldsCatalog(ctx context.Context, tx pgx.Tx, actor Actor) (*FieldCatalog, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	out := &FieldCatalog{DataTypes: FieldDataTypes, MultiTypes: multiTypes, Colors: OptionColors}
	q := fieldsql.New(tx)
	keys, err := q.ElementTypeKeysByName(ctx)
	if err != nil {
		return nil, err
	}
	for _, k := range keys {
		t, err := LoadType(ctx, tx, k)
		if err != nil {
			return nil, err
		}
		out.Types = append(out.Types, FieldCatalogType{Key: t.Key, Name: t.Name, Module: t.Module, Phases: t.States})
	}
	if out.Groups, err = q.GroupNamesOrdered(ctx); err != nil {
		return nil, err
	}
	sets, err := q.CatalogOptionSets(ctx)
	if err != nil {
		return nil, err
	}
	out.OptionSets = make([]CatalogSet, len(sets))
	for i, r := range sets {
		out.OptionSets[i] = CatalogSet{ID: r.ID, Name: r.Name, Kind: r.Kind, Fields: int(r.Fields)}
	}
	if out.BaseCurrency, err = q.TenantBaseCurrency(ctx); err != nil {
		return nil, err
	}
	if out.Types == nil {
		out.Types = []FieldCatalogType{}
	}
	return out, nil
}
