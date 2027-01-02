package fields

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

	"regia/internal/engine/core"
	"regia/internal/engine/internal/fieldsql"
)

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// normText controlla lunghezza e tipo dei campi testo.
func normText(d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, core.Required(d.Key, "serve un testo")
	}
	max := 1000
	if d.DataType == "text" {
		max = 100_000
	}
	if utf8.RuneCountInString(s) > max {
		return nil, core.Invalid(d.Key, "testo troppo lungo (massimo %d caratteri)", max)
	}
	return strings.TrimSpace(s), nil
}

// normURL accetta solo indirizzi http(s) completi.
func normURL(d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, core.Required(d.Key, "serve un indirizzo web")
	}
	s = strings.TrimSpace(s)
	if len(s) > 2000 {
		return nil, core.TooLong(d.Key, 2000, "indirizzo troppo lungo (massimo 2000 caratteri)")
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(s, " \t\n") {
		return nil, core.InvalidValue(d.Key, "indirizzo web non valido: scrivilo per intero, con http:// o https://")
	}
	return s, nil
}

// normNumber controlla i numeri interi e decimali e il loro intervallo.
func normNumber(d FieldDef, v any) (any, error) {
	f, err := Number(v)
	if err != nil {
		return nil, core.Required(d.Key, "serve un numero")
	}
	if d.DataType == "integer" && f != math.Trunc(f) {
		return nil, core.Required(d.Key, "serve un numero intero")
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
		m, err := d.Settings.Minutes(x)
		if err != nil {
			return nil, core.Invalid(d.Key, "%v", err)
		}
		mins = m
	default:
		f, err := Number(v)
		if err != nil || f != math.Trunc(f) {
			return nil, core.Required(d.Key, "serve una durata in minuti o come «2g 3h 30m»")
		}
		mins = f
	}
	if mins < 0 {
		return nil, core.InvalidCode("validation.not_negative", d.Key, "la durata non può essere negativa")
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
		f, err := Number(x["amount"])
		if err != nil {
			return 0, "", core.Required(d.Key, "serve un importo")
		}
		currency := ""
		if c, ok := x["currency"].(string); ok {
			currency = strings.ToUpper(strings.TrimSpace(c))
		}
		return f, currency, nil
	default:
		f, err := Number(v)
		if err != nil {
			return 0, "", core.Required(d.Key, "serve un importo")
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
		return nil, core.InvalidValue(d.Key, "valuta non valida: codice ISO 4217 di tre lettere (es. EUR)")
	}
	amount = math.Round(amount*100) / 100
	if math.Abs(amount) >= 1e13 {
		return nil, core.Invalid(d.Key, "importo fuori scala")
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
		return nil, core.Required(d.Key, "serve una data AAAA-MM-GG")
	}
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return nil, core.DateInvalid(d.Key, "data non valida, formato AAAA-MM-GG")
	}
	return s, nil
}

// normDateTime accetta data e ora RFC 3339 e le salva in UTC.
func normDateTime(d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, core.Required(d.Key, "serve una data e ora")
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	if err != nil {
		return nil, core.Invalid(d.Key, "data e ora non valide: formato RFC 3339, es. 2026-11-24T10:30:00+01:00")
	}
	return t.UTC().Format(time.RFC3339), nil
}

// normOption risolve il nome o l'id di un'opzione attiva dell'insieme del campo.
func normOption(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok || d.OptionSetID == nil {
		return nil, core.Required(d.Key, "serve il nome di un'opzione")
	}
	id, err := fieldsql.New(tx).ActiveOptionByNameOrID(ctx, fieldsql.ActiveOptionByNameOrIDParams{
		OptionSetID: *d.OptionSetID, Ref: strings.TrimSpace(s)})
	if err != nil {
		return nil, core.NotFound(d.Key, "", "opzione %q inesistente", s)
	}
	return id, nil
}

// normMember verifica che il membro esista e, se richiesto, sia nel gruppo del campo.
func normMember(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, core.Required(d.Key, "serve l'id di un membro")
	}
	chk, err := fieldsql.New(tx).MemberRefCheck(ctx, fieldsql.MemberRefCheckParams{Member: s, GroupName: d.Settings.Group})
	if err != nil {
		return nil, err
	}
	if !chk.Found {
		return nil, core.InvalidCode("validation.member_not_found", d.Key, "membro inesistente")
	}
	if !chk.InGroup {
		return nil, core.Required(d.Key, "per «%s» serve un membro del gruppo %s", d.Name, d.Settings.Group)
	}
	return s, nil
}

// normGroup risolve un gruppo per id o nome e rispetta l'elenco di quelli ammessi.
func normGroup(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, core.Required(d.Key, "serve un gruppo")
	}
	grp, err := fieldsql.New(tx).GroupByIDOrName(ctx, strings.TrimSpace(s))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.NotFound(d.Key, "group", "gruppo %q inesistente", s)
	}
	if err != nil {
		return nil, err
	}
	if len(d.Settings.Groups) > 0 && !slices.ContainsFunc(d.Settings.Groups, func(g string) bool { return strings.EqualFold(g, grp.Name) }) {
		return nil, core.Invalid(d.Key, "per «%s» sono ammessi solo i gruppi %s", d.Name, strings.Join(d.Settings.Groups, ", "))
	}
	return grp.ID, nil
}

// normElement risolve la chiave di un elemento e rispetta i tipi ammessi.
func normElement(ctx context.Context, tx pgx.Tx, d FieldDef, v any) (any, error) {
	s, ok := v.(string)
	if !ok {
		return nil, core.Required(d.Key, "serve la chiave di un elemento, es. DEM-12")
	}
	s = strings.TrimSpace(s)
	ref, err := lookupElementRef(ctx, tx, d.Key, s)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.NotFound(d.Key, "element", "elemento %s inesistente", s)
	}
	if err != nil {
		return nil, err
	}
	if len(d.Settings.Types) > 0 && !slices.Contains(d.Settings.Types, ref.TypeKey) {
		return nil, core.Invalid(d.Key, "per «%s» sono ammessi solo elementi di tipo %s", d.Name, strings.Join(d.Settings.Types, ", "))
	}
	return ref.ID, nil
}

func (d FieldDef) inRange(f float64) error {
	if d.Settings.Min != nil && f < *d.Settings.Min {
		return core.Invalid(d.Key, "il valore minimo è %s", fmtNum(*d.Settings.Min))
	}
	if d.Settings.Max != nil && f > *d.Settings.Max {
		return core.Invalid(d.Key, "il valore massimo è %s", fmtNum(*d.Settings.Max))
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

// Minutes legge una durata scritta a parole («2g 3h») con le ore al giorno del campo.
func (s FieldSettings) Minutes(text string) (float64, error) {
	return ParseDuration(text, s.hoursPerDay())
}

// Number accetta un numero JSON o un testo numerico (con la virgola decimale italiana).
func Number(v any) (float64, error) {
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
	if f, err := Number(s); err == nil {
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
