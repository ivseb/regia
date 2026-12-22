package fields

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/audit"
)

// Amministrazione dei campi personalizzati (Configurazione → Campi): definizioni, insiemi
// di valori, associazioni ai tipi di elemento, archiviazione, export e import in JSON.
// Serve fields.admin (ruolo di sistema "Amministratore dei campi") oppure tenant.admin.
// Ogni modifica lascia una voce nell'audit.

// PermFieldsAdmin è il permesso dell'amministratore dei campi.
const PermFieldsAdmin = "fields.admin"

// FieldsBundleFormat identifica il formato di export e import della configurazione dei campi.
const FieldsBundleFormat = "regia.fields/v1"

func requireFieldsAdmin(a core.Actor) error {
	if a.Has(PermFieldsAdmin) || a.Has("tenant.admin") {
		return nil
	}
	return core.ErrForbidden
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
		return nil, core.ErrNotFound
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

func auditField(ctx context.Context, tx pgx.Tx, actor core.Actor, action, fieldID string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "field", EntityID: fieldID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// ListFields elenca i campi del tenant con opzioni, associazioni e uso.
func (s *Service) ListFields(ctx context.Context, tx pgx.Tx, actor core.Actor) ([]FieldConfig, error) {
	if err := requireFieldsAdmin(actor); err != nil {
		return nil, err
	}
	return s.fieldConfigs(ctx, tx, "")
}

// GetField restituisce un campo (per id o chiave) con il numero di elementi che lo usano.
func (s *Service) GetField(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string) (*FieldConfig, error) {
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
		return nil, core.ErrNotFound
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

// CreateField crea un campo (per i campi a scelta, con il suo insieme di valori o uno esistente).
func (s *Service) CreateField(ctx context.Context, tx pgx.Tx, actor core.Actor, in FieldInput) (*FieldConfig, error) {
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
		if err := q.SetFieldDefault(ctx, fieldsql.SetFieldDefaultParams{ID: id, DefaultValue: config.JsonBytes(def)}); err != nil {
			return nil, err
		}
	}
	if err := auditField(ctx, tx, actor, "field.create", id, FieldCreateAudit{Key: key, DataType: in.DataType, Multi: multi}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, id)
}

// updatedFieldKey calcola la chiave dopo l'aggiornamento e dice se è cambiata.
func updatedFieldKey(ctx context.Context, tx pgx.Tx, f *fieldRow, in FieldInput, used bool) (string, bool, error) {
	if in.Key == nil || strings.TrimSpace(*in.Key) == f.key {
		return f.key, false, nil
	}
	key := strings.TrimSpace(*in.Key)
	if used {
		return "", false, core.Invalid("key", "la chiave non cambia su un campo con valori: aggiungi un alias")
	}
	if f.system {
		return "", false, core.Invalid("key", "la chiave di un campo di sistema non cambia")
	}
	if !fieldKeyRe.MatchString(key) {
		return "", false, core.InvalidValue("key", "chiave non valida: lettere minuscole senza accenti, cifre e _")
	}
	taken, err := fieldsql.New(tx).FieldKeyTakenByOther(ctx, fieldsql.FieldKeyTakenByOtherParams{ID: f.id, Key: key})
	if err != nil {
		return "", false, err
	}
	if taken {
		return "", false, core.Duplicate("key", "la chiave %q è già usata da un altro campo", key)
	}
	return key, true, nil
}

// updatedFieldMulti calcola la molteplicità dopo l'aggiornamento e dice se è cambiata.
func updatedFieldMulti(f *fieldRow, in FieldInput, used bool) (bool, bool, error) {
	if in.Multi == nil || *in.Multi == f.multi {
		return f.multi, false, nil
	}
	if used {
		return false, false, core.Invalid("multi", "la molteplicità non cambia su un campo con valori")
	}
	if *in.Multi && !slices.Contains(multiTypes, f.dataType) {
		return false, false, core.Invalid("multi", "il tipo %s non ammette più valori", f.dataType)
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
			return core.TooLong("help", 1000, "aiuto troppo lungo (massimo 1000 caratteri)")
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
		upd.SetDefault, upd.DefaultValue = true, config.JsonBytes(def)
		*changed = append(*changed, "default")
	}
	return nil
}

// UpdateField modifica un campo. Su un campo in uso non cambiano chiave, tipo di dato e
// molteplicità (i valori salvati non si convertono): si aggiunge un alias o un campo nuovo.
func (s *Service) UpdateField(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, in FieldInput) (*FieldConfig, error) {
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
		return nil, core.Invalid("data_type", "il tipo di dato non cambia dopo la creazione: crea un nuovo campo")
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
	if err := auditField(ctx, tx, actor, action, f.id, FieldChangeAudit{Key: key, Changed: changed}); err != nil {
		return nil, err
	}
	return s.GetField(ctx, tx, actor, f.id)
}

// DeleteField elimina un campo senza valori; un campo usato si archivia.
func (s *Service) DeleteField(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string) error {
	if err := requireFieldsAdmin(actor); err != nil {
		return err
	}
	f, err := loadFieldRow(ctx, tx, ref, true)
	if err != nil {
		return err
	}
	if f.system {
		return core.Invalid("field", "un campo di sistema non si elimina: archivialo")
	}
	q := fieldsql.New(tx)
	n, err := q.CountFieldElements(ctx, f.id)
	if err != nil {
		return err
	}
	if n > 0 {
		return core.Invalid("field", "il campo ha valori in %d elementi: non si elimina, si archivia (i valori restano)", n)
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
	Key    string       `json:"key"`
	Name   string       `json:"name"`
	Module string       `json:"module"`
	Phases []core.State `json:"phases"`
}

// CatalogSet è un insieme di valori condivisibile tra campi a scelta.
type CatalogSet struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Fields int    `json:"fields"`
}

// FieldsCatalog restituisce i riferimenti per l'editor dei campi.
func (s *Service) FieldsCatalog(ctx context.Context, tx pgx.Tx, actor core.Actor) (*FieldCatalog, error) {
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
		t, err := core.LoadType(ctx, tx, k)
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
