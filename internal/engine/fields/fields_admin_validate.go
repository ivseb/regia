package fields

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
	"regia/internal/platform/db"
)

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
		if out.FromDiscovery, err = discoveryPieces(in.FromDiscovery); err != nil {
			return out, err
		}
	}
	if dataType == "duration" && in.HoursPerDay != 0 {
		if in.HoursPerDay < 1 || in.HoursPerDay > 24 {
			return out, core.OutOfRange("settings.hours_per_day", 1, 24, "ore per giornata tra 1 e 24")
		}
		out.HoursPerDay = in.HoursPerDay
	}
	return out, nil
}

// discoveryPieces controlla le parti del documento di Discovery che riempiono il campo e le mette in ordine di lettura.
func discoveryPieces(in []string) ([]string, error) {
	for _, k := range in {
		if !slices.Contains(DiscoveryPieces, k) {
			return nil, core.InvalidValue("settings.from_discovery", "parte del documento non prevista")
		}
	}
	var out []string
	for _, k := range DiscoveryPieces {
		if slices.Contains(in, k) {
			out = append(out, k)
		}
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
			return core.NotFound("settings.types", "type", "tipo di elemento %q inesistente", k)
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
			return core.NotFound("settings.group", "group", "gruppo %q inesistente", g)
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
			return core.NotFound("settings.groups", "group", "gruppo %q inesistente", g)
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
			return core.InvalidValue("settings.currency", "valuta non valida: codice ISO 4217 di tre lettere (es. EUR)")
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
			return core.Invalid("settings.max", "il massimo è minore del minimo")
		}
	}
	return nil
}

func cleanName(field, s string, max int) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", core.InvalidCode("validation.name_required", field, "il nome è obbligatorio")
	}
	if utf8.RuneCountInString(s) > max {
		return "", core.Invalid(field, "massimo %d caratteri", max)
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
			return nil, core.InvalidValue("aliases", "alias %q non valido: lettere minuscole, cifre e _, inizia con una lettera", a)
		}
		taken, err := fieldsql.New(tx).FieldAliasOwner(ctx, fieldsql.FieldAliasOwnerParams{FieldID: fieldID, Alias: a})
		if err == nil {
			return nil, core.Duplicate("aliases", "l'alias %q è già usato dal campo «%s»", a, taken)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		out = append(out, a)
	}
	if len(out) > 10 {
		return nil, core.Invalid("aliases", "al massimo 10 alias")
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
		return nil, core.InvalidValue("default", "valore predefinito non valido")
	}
	if IsEmptyValue(v) {
		return nil, nil
	}
	d.Key = "default"
	out, _, err := Normalize(ctx, tx, []FieldDef{d}, nil, map[string]any{"default": v}, true)
	if err != nil {
		return nil, err
	}
	return out["default"], nil
}

// ValidColor dice se il colore è uno di quelli ammessi per le opzioni.
func ValidColor(c string) bool { return slices.Contains(OptionColors, c) }

// validateNewFieldHead controlla chiave, nome, tipo di dato e molteplicità di un campo nuovo.
func validateNewFieldHead(ctx context.Context, q *fieldsql.Queries, in FieldInput) (key, name string, multi bool, err error) {
	if in.Key != nil {
		key = strings.TrimSpace(*in.Key)
	}
	if !fieldKeyRe.MatchString(key) {
		return "", "", false, core.InvalidValue("key", "chiave non valida: lettere minuscole senza accenti, cifre e _, inizia con una lettera (es. data_go_live)")
	}
	taken, err := q.FieldKeyTaken(ctx, key)
	if err != nil {
		return "", "", false, err
	}
	if taken {
		return "", "", false, core.Duplicate("key", "la chiave %q è già usata da un altro campo", key)
	}
	if in.Name != nil {
		name = *in.Name
	}
	name, err = cleanName("name", name, 200)
	if err != nil {
		return "", "", false, err
	}
	if !slices.Contains(FieldDataTypes, in.DataType) {
		return "", "", false, core.InvalidValue("data_type", "tipo di dato %q non ammesso", in.DataType)
	}
	multi = in.Multi != nil && *in.Multi
	if multi && !slices.Contains(multiTypes, in.DataType) {
		return "", "", false, core.Invalid("multi", "il tipo %s non ammette più valori", in.DataType)
	}
	return key, name, multi, nil
}

// validateNewFieldBody controlla impostazioni, alias e aiuto di un campo nuovo e ne assegna l'id.
func validateNewFieldBody(ctx context.Context, tx pgx.Tx, in *FieldInput, key string) (settings FieldSettings, id string, aliases []string, help string, err error) {
	if in.DataType == "computed" && in.Settings == nil {
		in.Settings = &FieldSettings{}
	}
	if in.DataType == "computed" && len(in.Default) > 0 && string(in.Default) != "null" {
		return settings, "", nil, "", core.InvalidCode("validation.fields.computed_readonly", "default", "un campo calcolato non ha un valore predefinito")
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
			return settings, "", nil, "", core.TooLong("help", 1000, "aiuto troppo lungo (massimo 1000 caratteri)")
		}
	}
	return settings, id, aliases, help, nil
}
