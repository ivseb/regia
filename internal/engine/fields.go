package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/fieldsql"
)

// Campi personalizzati.
//
// Forma salvata in elements.fields (fonte di verità), per tipo di dato:
//
//	string, text, url   testo (url: http o https, verificato)
//	integer, decimal    numero
//	duration            minuti interi (in ingresso anche "2g 3h 30m")
//	money               {"amount": 1200.5, "currency": "EUR"}
//	boolean             vero o falso
//	date                "AAAA-MM-GG"; datetime: RFC 3339 in UTC
//	enum, version       id dell'opzione (in ingresso anche il nome)
//	member, group       id del membro o del gruppo (gruppo anche per nome)
//	element             id dell'elemento (in ingresso anche la chiave DEM-12)
//
// I campi multipli salvano un elenco senza doppioni. L'indice tipizzato element_values
// (una riga per valore) si riscrive nella stessa transazione: v_num per numeri, importi,
// durate e booleani, v_ts per date, v_ref per opzioni, persone, gruppi ed elementi, v_text
// per i testi.

// FieldSettings sono i vincoli del campo (field_defs.settings).
type FieldSettings struct {
	// Types: per "element", chiavi dei tipi di elemento ammessi (vuoto = tutti).
	Types []string `json:"types,omitempty"`
	// Group: per "member", solo i membri di questo gruppo (per nome).
	Group string `json:"group,omitempty"`
	// Groups: per "group", gruppi ammessi (per nome; vuoto = tutti).
	Groups []string `json:"groups,omitempty"`
	// Currency: per "money", valuta proposta (ISO 4217); vuota = valuta base del tenant.
	Currency string `json:"currency,omitempty"`
	// Min e Max: limiti per numeri, importi e durate (in minuti).
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
	// HoursPerDay: per "duration", ore di una giornata lavorativa (default 8).
	HoursPerDay float64 `json:"hours_per_day,omitempty"`
	// Markdown: per "text", il valore si mostra come Markdown (titoli, elenchi, grassetto, link).
	Markdown bool `json:"markdown,omitempty"`
	// Formula: per "computed", come si ricava il valore dagli altri campi (fields_computed.go).
	Formula *Formula `json:"formula,omitempty"`
}

// FieldDef è un campo personalizzato associato a un tipo, con le regole dell'associazione.
type FieldDef struct {
	ID          string
	Key         string
	Name        string
	DataType    string
	Multi       bool
	OptionSetID *string
	Required    bool
	Settings    FieldSettings
	Default     any
	Help        string
	Archived    bool
	Section     string
	VisibleWhen string
	// RequiredFrom: fase da cui il campo è obbligatorio (gate implicito sui passaggi).
	RequiredFrom string
	// EditableUntil: fase fino a cui il campo si modifica; dopo è bloccato (fields_blocks.go).
	EditableUntil string
	Ordinal       int
}

func fieldDefOf(r fieldsql.TypeFieldDefsRow) FieldDef {
	d := FieldDef{ID: r.ID, Key: r.Key, Name: r.Name, DataType: r.DataType, Multi: r.IsMulti, OptionSetID: r.OptionSetID,
		Required: r.Required, Help: r.Help, Archived: r.Archived, Section: r.Section, VisibleWhen: r.VisibleWhen,
		RequiredFrom: r.RequiredFrom, EditableUntil: r.EditableUntil, Ordinal: int(r.Ordinal)}
	if len(r.Settings) > 0 {
		_ = json.Unmarshal(r.Settings, &d.Settings)
	}
	if len(r.DefaultValue) > 0 {
		_ = json.Unmarshal(r.DefaultValue, &d.Default)
	}
	return d
}

func loadTypeFields(ctx context.Context, tx pgx.Tx, typeID string) ([]FieldDef, error) {
	rows, err := fieldsql.New(tx).TypeFieldDefs(ctx, typeID)
	if err != nil {
		return nil, err
	}
	out := make([]FieldDef, len(rows))
	for i, r := range rows {
		out[i] = fieldDefOf(r)
	}
	return out, nil
}

// valueRow è una riga dell'indice tipizzato element_values.
type valueRow struct {
	fieldID string
	ord     int
	text    *string
	num     *float64
	ts      *time.Time
	ref     *string
}

// isEmptyValue: nil, testo vuoto o elenco vuoto valgono "nessun valore".
func isEmptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	}
	return false
}

// I valori dei campi personalizzati sono mappe (chiave del campo → valore) perché i campi li definisce
// l'utente: la forma di ogni valore cambia con il tipo di dato.

// normalize valida i valori in ingresso e restituisce la forma salvata in fields
// (opzioni e membri per id) più le righe dell'indice tipizzato.
// partial = true: aggiornamento, i campi assenti non si toccano e i required non si verificano.
func normalize(ctx context.Context, tx pgx.Tx, defs []FieldDef, current, in map[string]any, partial bool) (map[string]any, []valueRow, error) {
	byKey := make(map[string]FieldDef, len(defs))
	for _, d := range defs {
		byKey[d.Key] = d
	}
	out := map[string]any{}
	for k, v := range current {
		out[k] = v
	}
	nc := &normCtx{}
	for k, v := range in {
		d, ok := byKey[k]
		if !ok {
			return nil, nil, NotFound(k, "field", "campo inesistente per questo tipo")
		}
		if err := nc.applyInput(ctx, tx, d, k, v, out); err != nil {
			return nil, nil, err
		}
	}
	// Campi calcolati: dopo i valori scritti, prima dei predefiniti e dell'indice.
	computeAll(defs, out)
	if !partial {
		if err := fillDefaultsAndRequired(defs, in, out); err != nil {
			return nil, nil, err
		}
	}
	return out, indexRows(defs, out), nil
}

// applyInput normalizza il valore di un solo campo e lo scrive (o lo toglie) in out.
func (nc *normCtx) applyInput(ctx context.Context, tx pgx.Tx, d FieldDef, k string, v any, out map[string]any) error {
	if d.Archived {
		return invalid(k, "il campo «%s» è archiviato: non si modifica più", d.Name)
	}
	if d.DataType == "computed" {
		return computedInput(d, out, v)
	}
	if isEmptyValue(v) {
		delete(out, k)
		return nil
	}
	vals, err := inputValues(d, k, v)
	if err != nil {
		return err
	}
	stored := make([]any, 0, len(vals))
	seen := map[string]bool{}
	for _, one := range vals {
		if isEmptyValue(one) {
			continue
		}
		sv, err := nc.normalizeOne(ctx, tx, d, one)
		if err != nil {
			return err
		}
		if sig := fmt.Sprint(sv); !seen[sig] {
			seen[sig] = true
			stored = append(stored, sv)
		}
	}
	switch {
	case len(stored) == 0:
		delete(out, k)
	case d.Multi:
		out[k] = stored
	default:
		out[k] = stored[0]
	}
	return nil
}

// inputValues riduce l'ingresso a un elenco di valori, rifiutando elenchi su campi singoli.
func inputValues(d FieldDef, k string, v any) ([]any, error) {
	if !d.Multi {
		if _, isList := v.([]any); isList {
			return nil, invalid(k, "il campo «%s» accetta un solo valore", d.Name)
		}
		return []any{v}, nil
	}
	arr, ok := v.([]any)
	if !ok {
		arr = []any{v} // un solo valore per un campo multiplo
	}
	if len(arr) > 200 {
		return nil, invalid(k, "troppi valori (massimo 200)")
	}
	return arr, nil
}

// fillDefaultsAndRequired completa i predefiniti e verifica gli obbligatori negli inserimenti completi.
func fillDefaultsAndRequired(defs []FieldDef, in, out map[string]any) error {
	// Valori predefiniti per i campi non compilati.
	for _, d := range defs {
		if _, ok := out[d.Key]; ok || d.Archived || isEmptyValue(d.Default) {
			continue
		}
		if _, given := in[d.Key]; given {
			continue // svuotato di proposito
		}
		out[d.Key] = d.Default
	}
	// Gli obbligatori con visibilità condizionale si verificano sui passaggi di fase.
	for _, d := range defs {
		if _, ok := out[d.Key]; d.Required && !ok && !d.Archived && d.VisibleWhen == "" {
			return Required(d.Key, "campo obbligatorio: %s", d.Name)
		}
	}
	return nil
}

// indexRows calcola le righe dell'indice per i campi associati al tipo.
func indexRows(defs []FieldDef, fields map[string]any) []valueRow {
	var rows []valueRow
	for _, d := range defs {
		v, ok := fields[d.Key]
		if !ok || v == nil {
			continue
		}
		vals, isList := v.([]any)
		if !isList {
			vals = []any{v}
		}
		for i, one := range vals {
			if r, ok := indexRow(d, i, one); ok {
				rows = append(rows, r)
			}
		}
	}
	return rows
}

// normCtx tiene i dati letti una volta per richiesta (valuta base del tenant).
type normCtx struct {
	baseCurrency string
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// normalizeOne smista il valore al controllo del suo tipo di dato.
func (nc *normCtx) normalizeOne(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	switch d.DataType {
	case "string", "text":
		return normText(d, v)
	case "url":
		return normURL(d, v)
	case "integer", "decimal":
		return normNumber(d, v)
	case "duration":
		return normDuration(d, v)
	case "money":
		return nc.normMoney(ctx, tx, d, v)
	case "boolean":
		b, ok := v.(bool)
		if !ok {
			return nil, Required(d.Key, "serve vero o falso")
		}
		return b, nil
	case "date":
		return normDate(d, v)
	case "datetime":
		return normDateTime(d, v)
	case "enum", "version":
		return normOption(ctx, tx, d, v)
	case "member":
		return normMember(ctx, tx, d, v)
	case "group":
		return normGroup(ctx, tx, d, v)
	case "element":
		return normElement(ctx, tx, d, v)
	default:
		return nil, invalid(d.Key, "tipo di campo %q non supportato per i valori degli elementi", d.DataType)
	}
}

// normText controlla lunghezza e tipo dei campi testo.
func normText(d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, Required(d.Key, "serve un testo")
	}
	max := 1000
	if d.DataType == "text" {
		max = 100_000
	}
	if utf8.RuneCountInString(s) > max {
		return nil, invalid(d.Key, "testo troppo lungo (massimo %d caratteri)", max)
	}
	return strings.TrimSpace(s), nil
}

// normURL accetta solo indirizzi http(s) completi.
func normURL(d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, Required(d.Key, "serve un indirizzo web")
	}
	s = strings.TrimSpace(s)
	if len(s) > 2000 {
		return nil, TooLong(d.Key, 2000, "indirizzo troppo lungo (massimo 2000 caratteri)")
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(s, " \t\n") {
		return nil, InvalidValue(d.Key, "indirizzo web non valido: scrivilo per intero, con http:// o https://")
	}
	return s, nil
}

// normNumber controlla i numeri interi e decimali e il loro intervallo.
func normNumber(d FieldDef, v any) (any, error) {
	f, err := number(v)
	if err != nil {
		return nil, Required(d.Key, "serve un numero")
	}
	if d.DataType == "integer" && f != math.Trunc(f) {
		return nil, Required(d.Key, "serve un numero intero")
	}
	if err := d.inRange(f); err != nil {
		return nil, err
	}
	return f, nil
}

// normDuration porta una durata (testo o minuti) in minuti.
func normDuration(d FieldDef, v any) (any, error) {
	var mins float64
	switch x := v.(type) {
	case string:
		m, err := ParseDuration(x, d.Settings.hoursPerDay())
		if err != nil {
			return nil, invalid(d.Key, "%v", err)
		}
		mins = m
	default:
		f, err := number(v)
		if err != nil || f != math.Trunc(f) {
			return nil, Required(d.Key, "serve una durata in minuti o come «2g 3h 30m»")
		}
		mins = f
	}
	if mins < 0 {
		return nil, InvalidCode("validation.not_negative", d.Key, "la durata non può essere negativa")
	}
	if err := d.inRange(mins); err != nil {
		return nil, err
	}
	return mins, nil
}

// moneyInput estrae importo e valuta (eventuale) dal valore grezzo.
func moneyInput(d FieldDef, v any) (float64, string, error) {
	switch x := v.(type) {
	case map[string]any:
		f, err := number(x["amount"])
		if err != nil {
			return 0, "", Required(d.Key, "serve un importo")
		}
		currency := ""
		if c, ok := x["currency"].(string); ok {
			currency = strings.ToUpper(strings.TrimSpace(c))
		}
		return f, currency, nil
	default:
		f, err := number(v)
		if err != nil {
			return 0, "", Required(d.Key, "serve un importo")
		}
		return f, "", nil
	}
}

// normMoney controlla importo e valuta; la valuta base del tenant si legge una volta sola.
func (nc *normCtx) normMoney(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	amount, currency, err := moneyInput(d, v)
	if err != nil {
		return nil, err
	}
	if currency == "" {
		currency = d.Settings.Currency
	}
	if currency == "" {
		if nc.baseCurrency == "" {
			cur, err := fieldsql.New(tx).TenantBaseCurrency(ctx)
			if err != nil {
				return nil, err
			}
			nc.baseCurrency = cur
		}
		currency = nc.baseCurrency
	}
	if !currencyRe.MatchString(currency) {
		return nil, InvalidValue(d.Key, "valuta non valida: codice ISO 4217 di tre lettere (es. EUR)")
	}
	amount = math.Round(amount*100) / 100
	if math.Abs(amount) >= 1e13 {
		return nil, invalid(d.Key, "importo fuori scala")
	}
	if err := d.inRange(amount); err != nil {
		return nil, err
	}
	return map[string]any{"amount": amount, "currency": currency}, nil
}

// normDate accetta solo date AAAA-MM-GG.
func normDate(d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, Required(d.Key, "serve una data AAAA-MM-GG")
	}
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return nil, DateInvalid(d.Key, "data non valida, formato AAAA-MM-GG")
	}
	return s, nil
}

// normDateTime accetta data e ora RFC 3339 e le salva in UTC.
func normDateTime(d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, Required(d.Key, "serve una data e ora")
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	if err != nil {
		return nil, invalid(d.Key, "data e ora non valide: formato RFC 3339, es. 2026-11-24T10:30:00+01:00")
	}
	return t.UTC().Format(time.RFC3339), nil
}

// normOption risolve il nome o l'id di un'opzione attiva dell'insieme del campo.
func normOption(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok || d.OptionSetID == nil {
		return nil, Required(d.Key, "serve il nome di un'opzione")
	}
	id, err := fieldsql.New(tx).ActiveOptionByNameOrID(ctx, fieldsql.ActiveOptionByNameOrIDParams{
		OptionSetID: *d.OptionSetID, Ref: strings.TrimSpace(s)})
	if err != nil {
		return nil, NotFound(d.Key, "", "opzione %q inesistente", s)
	}
	return id, nil
}

// normMember verifica che il membro esista e, se richiesto, sia nel gruppo del campo.
func normMember(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, Required(d.Key, "serve l'id di un membro")
	}
	chk, err := fieldsql.New(tx).MemberRefCheck(ctx, fieldsql.MemberRefCheckParams{Member: s, GroupName: d.Settings.Group})
	if err != nil {
		return nil, err
	}
	if !chk.Found {
		return nil, invalidCode("validation.member_not_found", d.Key, "membro inesistente")
	}
	if !chk.InGroup {
		return nil, Required(d.Key, "per «%s» serve un membro del gruppo %s", d.Name, d.Settings.Group)
	}
	return s, nil
}

// normGroup risolve un gruppo per id o nome e rispetta l'elenco di quelli ammessi.
func normGroup(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, Required(d.Key, "serve un gruppo")
	}
	grp, err := fieldsql.New(tx).GroupByIDOrName(ctx, strings.TrimSpace(s))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound(d.Key, "group", "gruppo %q inesistente", s)
	}
	if err != nil {
		return nil, err
	}
	if len(d.Settings.Groups) > 0 && !slices.ContainsFunc(d.Settings.Groups, func(g string) bool { return strings.EqualFold(g, grp.Name) }) {
		return nil, invalid(d.Key, "per «%s» sono ammessi solo i gruppi %s", d.Name, strings.Join(d.Settings.Groups, ", "))
	}
	return grp.ID, nil
}

// normElement risolve la chiave di un elemento e rispetta i tipi ammessi.
func normElement(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, Required(d.Key, "serve la chiave di un elemento, es. DEM-12")
	}
	s = strings.TrimSpace(s)
	ref, err := lookupElementRef(ctx, tx, d.Key, s)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound(d.Key, "element", "elemento %s inesistente", s)
	}
	if err != nil {
		return nil, err
	}
	if len(d.Settings.Types) > 0 && !slices.Contains(d.Settings.Types, ref.TypeKey) {
		return nil, invalid(d.Key, "per «%s» sono ammessi solo elementi di tipo %s", d.Name, strings.Join(d.Settings.Types, ", "))
	}
	return ref.ID, nil
}

func (d FieldDef) inRange(f float64) error {
	if d.Settings.Min != nil && f < *d.Settings.Min {
		return invalid(d.Key, "il valore minimo è %s", fmtNum(*d.Settings.Min))
	}
	if d.Settings.Max != nil && f > *d.Settings.Max {
		return invalid(d.Key, "il valore massimo è %s", fmtNum(*d.Settings.Max))
	}
	return nil
}

func fmtNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func (s FieldSettings) hoursPerDay() float64 {
	if s.HoursPerDay > 0 && s.HoursPerDay <= 24 {
		return s.HoursPerDay
	}
	return 8
}

// number accetta un numero JSON o un testo numerico (con la virgola decimale italiana).
func number(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, errors.New("numero non valido")
		}
		return x, nil
	case int:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case json.Number:
		return x.Float64()
	case string:
		s := strings.TrimSpace(x)
		if strings.Contains(s, ",") && !strings.Contains(s, ".") {
			s = strings.ReplaceAll(s, ",", ".")
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, errors.New("numero non valido")
		}
		return f, nil
	}
	return 0, errors.New("numero non valido")
}

var durSplitRe = regexp.MustCompile(`([a-z])\s*(\d)`)

var durPartRe = regexp.MustCompile(`(?i)^(\d+(?:[.,]\d+)?)\s*(settimane|settimana|sett|w|giorni|giorno|gg|g|d|ore|ora|h|minuti|minuto|min|m)$`)

// ParseDuration legge una durata come «1s 2g 3h 30m» (settimane di 5 giorni, giorni di
// hoursPerDay ore) o un numero di minuti. Restituisce i minuti.
func ParseDuration(s string, hoursPerDay float64) (float64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, errors.New("durata vuota")
	}
	if f, err := number(s); err == nil {
		return math.Round(f), nil
	}
	// "2g3h" senza spazi: si separano le parti.
	s = durSplitRe.ReplaceAllString(s, "$1 $2")
	total := 0.0
	for _, p := range strings.Fields(s) {
		m := durPartRe.FindStringSubmatch(p)
		if m == nil {
			return 0, fmt.Errorf("durata non valida: «%s» (usa ad esempio 2g 3h 30m)", p)
		}
		n, _ := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
		switch u := m[2]; {
		case strings.HasPrefix(u, "sett") || u == "w":
			total += n * 5 * hoursPerDay * 60
		case strings.HasPrefix(u, "g") || u == "d":
			total += n * hoursPerDay * 60
		case strings.HasPrefix(u, "or") || u == "h":
			total += n * 60
		default:
			total += n
		}
	}
	return math.Round(total), nil
}

// indexComputed indicizza un campo calcolato: numero per le percentuali, testo per le tabelle.
func indexComputed(r *valueRow, v any) {
	// Percentuale: numero; tabella: il nome dell'opzione.
	if f, err := number(v); err == nil {
		if _, isText := v.(string); !isText {
			r.num = &f
			return
		}
	}
	s := fmt.Sprint(v)
	r.text = &s
}

// indexPlainText indicizza i valori di testo tagliando quelli molto lunghi.
func indexPlainText(r *valueRow, d FieldDef, v any) {
	s := fmt.Sprint(v)
	if d.DataType == "text" && utf8.RuneCountInString(s) > 500 {
		// L'indice serve a filtrare e ordinare: per i testi lunghi basta l'inizio.
		s = string([]rune(s)[:500])
	}
	r.text = &s
}

func indexRow(d FieldDef, ord int, v any) (valueRow, bool) {
	r := valueRow{fieldID: d.ID, ord: ord}
	switch d.DataType {
	case "integer", "duration", "decimal":
		f, err := number(v)
		if err != nil {
			return r, false
		}
		r.num = &f
	case "money":
		m, ok := v.(map[string]any)
		if !ok {
			return r, false
		}
		f, err := number(m["amount"])
		if err != nil {
			return r, false
		}
		r.num = &f
	case "boolean":
		b, ok := v.(bool)
		if !ok {
			return r, false
		}
		f := 0.0
		if b {
			f = 1
		}
		r.num = &f
	case "date":
		s, _ := v.(string)
		t, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return r, false
		}
		r.ts = &t
	case "datetime":
		s, _ := v.(string)
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			return r, false
		}
		r.ts = &t
	case "enum", "version", "state", "member", "group", "element":
		s, ok := v.(string)
		if !ok || !uuidRe.MatchString(s) {
			return r, false
		}
		r.ref = &s
	case "computed":
		indexComputed(&r, v)
	default:
		indexPlainText(&r, d, v)
	}
	return r, true
}

// syncValues riscrive l'indice tipizzato dell'elemento per i campi del tipo (stessa
// transazione di fields). I valori dei campi tolti dal tipo restano, come in fields.
func syncValues(ctx context.Context, tx pgx.Tx, elementID string, defs []FieldDef, rows []valueRow) error {
	ids := make([]string, len(defs))
	for i, d := range defs {
		ids[i] = d.ID
	}
	q := fieldsql.New(tx)
	if err := q.DeleteElementValues(ctx, fieldsql.DeleteElementValuesParams{ElementID: elementID, FieldIds: ids}); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	params, err := valueParams(elementID, rows)
	if err != nil {
		return err
	}
	return q.InsertElementValue(ctx, params).Close()
}

// ---------------------------------------------------------------------
// Obbligatorietà per fase e visibilità condizionale

// mainPathIndex è la posizione della fase nel percorso principale (-1 = fuori percorso o inesistente).
func mainPathIndex(states []State, name string) int {
	i := 0
	for _, s := range states {
		if s.OffPath {
			continue
		}
		if strings.EqualFold(s.Name, name) {
			return i
		}
		i++
	}
	return -1
}

// requiredIn dice se il campo è obbligatorio quando l'elemento sta nella fase indicata.
// Le fasi fuori percorso (sospensioni, esiti negativi) non chiedono dati.
func (d FieldDef) requiredIn(states []State, phase string) bool {
	if d.Archived {
		return false
	}
	if len(states) == 0 {
		return d.Required
	}
	idx := mainPathIndex(states, phase)
	if idx < 0 {
		return false
	}
	if d.Required {
		return true
	}
	if d.RequiredFrom == "" {
		return false
	}
	from := mainPathIndex(states, d.RequiredFrom)
	return from >= 0 && idx >= from
}

// visibleWith valuta la condizione di visibilità (vuota = sempre visibile). Una condizione
// illeggibile (non dovrebbe accadere: si valida al salvataggio) lascia il campo visibile.
func (d FieldDef) visibleWith(f Facts) bool {
	if d.VisibleWhen == "" {
		return true
	}
	c, err := ParseCondition(d.VisibleWhen)
	if err != nil {
		return true
	}
	return c.Eval(f)
}

// factsInPhase copia i fatti con la fase sostituita (per valutare la visibilità nella fase di arrivo).
func factsInPhase(f Facts, phase State) Facts {
	out := make(Facts, len(f)+3)
	for k, v := range f {
		out[k] = v
	}
	out.Set("state", phase.Name)
	out.Set("phase", phase.Name)
	out.Set("category", phase.Category)
	return out
}

// missingForPhase elenca i nomi dei campi obbligatori (e visibili) ancora vuoti per entrare
// nella fase indicata: è il gate implicito dei campi personalizzati.
func (s *Service) missingForPhase(ctx context.Context, tx pgx.Tx, el *Element, states []State, target State, lf *lazyFacts) ([]string, error) {
	defs, err := lf.fieldDefs(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []string
	var facts Facts
	for _, d := range defs {
		if !d.requiredIn(states, target.Name) || !isEmptyValue(el.Fields[d.Key]) {
			continue
		}
		if d.VisibleWhen != "" {
			if facts == nil {
				f, err := lf.get(ctx, tx)
				if err != nil {
					return nil, err
				}
				facts = factsInPhase(f, target)
			}
			if !d.visibleWith(facts) {
				continue
			}
		}
		out = append(out, d.Name)
	}
	return out, nil
}

// requiredMessage è il motivo del blocco per i campi mancanti.
func requiredMessage(phase string, names []string) string {
	return fmt.Sprintf("per passare a «%s» compila: %s", phase, strings.Join(names, ", "))
}
