package demand

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
)

// Le motivazioni di una richiesta («perché si fa»). Cinque sono di partenza; l'organizzazione le rinomina, le riordina, ne
// toglie e ne aggiunge. Una motivazione tolta resta scritta sulle richieste che la usano, ma non si offre più.

const (
	maxDriverName = 60
	maxDrivers    = 30
)

// Driver è una motivazione. Name è vuoto per una di partenza lasciata com'è: il nome lo dà il catalogo dell'interfaccia.
type Driver struct {
	Key      string `json:"key"`
	Name     string `json:"name,omitempty"`
	Archived bool   `json:"archived,omitempty"`
}

// Drivers sono le motivazioni nell'ordine scelto, con quelle tolte in fondo.
type Drivers []Driver

// standardDrivers: chiave, parola delle condizioni e delle ricerche, nome nei report.
var standardDrivers = []struct{ key, word, label string }{
	{"strategic", "strategico", "Strategico"}, {"regulatory", "normativo", "Normativo"}, {"operational", "operativo", "Operativo"},
	{"efficiency", "efficienza", "Efficienza"}, {"risk", "rischio", "Riduzione del rischio"},
}

// ListDrivers legge le motivazioni dell'organizzazione; quelle di partenza se non ne ha scelte.
func ListDrivers(ctx context.Context, tx pgx.Tx) (Drivers, error) {
	rows, err := requestsql.New(tx).ListDrivers(ctx)
	if err != nil {
		return nil, err
	}
	out := make(Drivers, 0, max(len(rows), len(standardDrivers)))
	for _, r := range rows {
		out = append(out, Driver{Key: r.Key, Name: r.Name, Archived: r.Archived})
	}
	if len(out) == 0 {
		for _, d := range standardDrivers {
			out = append(out, Driver{Key: d.key})
		}
	}
	return out, nil
}

// Has dice se la motivazione esiste, anche tolta: una richiesta che la usa si salva ancora.
func (ds Drivers) Has(key string) bool {
	return slices.ContainsFunc(ds, func(d Driver) bool { return d.Key == key })
}

// Active sono le motivazioni che si possono scegliere.
func (ds Drivers) Active() Drivers {
	return slices.DeleteFunc(slices.Clone(ds), func(d Driver) bool { return d.Archived })
}

func (ds Drivers) custom(key string) string {
	if i := slices.IndexFunc(ds, func(d Driver) bool { return d.Key == key }); i >= 0 {
		return ds[i].Name
	}
	return ""
}

// Label è il nome da mostrare.
func (ds Drivers) Label(key string) string {
	if n := ds.custom(key); n != "" {
		return n
	}
	for _, d := range standardDrivers {
		if d.key == key {
			return d.label
		}
	}
	return key
}

// Word è la parola che si scrive in una ricerca o in una condizione.
func (ds Drivers) Word(key string) string {
	if n := ds.custom(key); n != "" {
		return strings.ToLower(n)
	}
	for _, d := range standardDrivers {
		if d.key == key {
			return d.word
		}
	}
	return key
}

// Words sono tutti i modi di scriverla che le condizioni riconoscono: la chiave, il nome scelto e la parola di partenza, così
// una regola scritta prima di rinominarla continua a valere.
func (ds Drivers) Words(key string) []any {
	out := []any{key, ds.Word(key)}
	for _, d := range standardDrivers {
		if d.key == key && d.word != out[1] {
			out = append(out, d.word)
		}
	}
	return out
}

// driverFactValues sono i valori proposti a chi scrive una condizione, e gli altri modi di scriverli.
func driverFactValues(ctx context.Context, tx pgx.Tx) (values, aliases []string, err error) {
	ds, err := ListDrivers(ctx, tx)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range ds {
		word := ds.Word(d.Key)
		if d.Archived {
			aliases = append(aliases, word)
		} else {
			values = append(values, word)
		}
		for _, w := range ds.Words(d.Key) {
			if s, _ := w.(string); s != word {
				aliases = append(aliases, s)
			}
		}
	}
	return values, aliases, nil
}

// SetDrivers sostituisce le motivazioni. Una nuova arriva senza chiave; una che manca si cancella, o si archivia se qualche
// richiesta la usa. Serve chi amministra i campi.
func (s *Service) SetDrivers(ctx context.Context, tx pgx.Tx, actor engine.Actor, in []Driver) (Drivers, error) {
	if !actor.Has("tenant.admin") && !actor.Has("fields.admin") {
		return nil, engine.ErrForbidden
	}
	before, err := ListDrivers(ctx, tx)
	if err != nil {
		return nil, err
	}
	next, err := cleanDrivers(before, in)
	if err != nil {
		return nil, err
	}
	q := requestsql.New(tx)
	used, err := q.UsedDrivers(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range before {
		if !next.Has(d.Key) && slices.Contains(used, d.Key) {
			next = append(next, Driver{Key: d.Key, Name: d.Name, Archived: true})
		}
	}
	if err := q.ClearDrivers(ctx); err != nil {
		return nil, err
	}
	for i, d := range next {
		if err := q.SaveDriver(ctx, requestsql.SaveDriverParams{Key: d.Key, Name: d.Name, Ordinal: int32(i), Archived: d.Archived}); err != nil {
			return nil, err
		}
	}
	return next, audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.drivers", EntityType: "settings", ActorAccountID: actor.AccountID,
		ActorMemberID: actor.MemberID, IP: actor.IP}, driversAudit{Before: before, After: next})
}

type driversAudit struct {
	Before Drivers `json:"before"`
	After  Drivers `json:"after"`
}

// cleanDrivers controlla l'elenco inviato e dà una chiave alle motivazioni nuove.
func cleanDrivers(before Drivers, in []Driver) (Drivers, error) {
	if len(in) == 0 {
		return nil, engine.Required("items", "serve almeno una motivazione")
	}
	if len(in) > maxDrivers {
		return nil, engine.InvalidCode("validation.demand.drivers_many", "items", "al massimo %d motivazioni", maxDrivers)
	}
	out, names := make(Drivers, 0, len(in)), map[string]bool{}
	for _, d := range in {
		d.Name, d.Archived = strings.TrimSpace(d.Name), false
		switch {
		case d.Key == "" && d.Name == "":
			return nil, engine.Required("name", "scrivi il nome della motivazione")
		case d.Key == "":
			d.Key = driverKey(d.Name, func(k string) bool { return before.Has(k) || out.Has(k) })
		case !before.Has(d.Key) || out.Has(d.Key):
			return nil, engine.InvalidValue("key", "motivazione inesistente o ripetuta")
		case d.Name == "" && before.custom(d.Key) != "" && !isStandard(d.Key):
			return nil, engine.Required("name", "scrivi il nome della motivazione")
		}
		if utf8.RuneCountInString(d.Name) > maxDriverName {
			return nil, engine.TooLong("name", maxDriverName, "il nome è troppo lungo (massimo %d caratteri)", maxDriverName)
		}
		out = append(out, d)
		label := strings.ToLower(out.Label(d.Key))
		if names[label] {
			return nil, engine.InvalidCode("validation.demand.drivers_twice", "name", "due motivazioni hanno lo stesso nome")
		}
		names[label] = true
	}
	return out, nil
}

// driverKey ricava la chiave dal nome («Continuità del servizio» → «continuita-del-servizio»), diversa da quelle già prese.
func driverKey(name string, taken func(string) bool) string {
	base := strings.Trim(clip.Runes(notKey.ReplaceAllString(plainLetters.Replace(strings.ToLower(name)), "-"), 34), "-")
	if base == "" {
		base = "motivazione"
	}
	key := base
	for n := 2; taken(key); n++ {
		key = fmt.Sprintf("%s-%d", base, n)
	}
	return key
}

var (
	notKey       = regexp.MustCompile(`[^a-z0-9]+`)
	plainLetters = strings.NewReplacer("à", "a", "á", "a", "è", "e", "é", "e", "ì", "i", "í", "i", "ò", "o", "ó", "o", "ù", "u", "ú", "u")
)

func isStandard(key string) bool {
	for _, d := range standardDrivers {
		if d.key == key {
			return true
		}
	}
	return false
}

// validateAll controlla i dati della richiesta, compresa la motivazione fra quelle dell'organizzazione.
func (d Data) validateAll(ctx context.Context, tx pgx.Tx) error {
	if d.Driver != nil && *d.Driver != "" {
		ds, err := ListDrivers(ctx, tx)
		if err != nil {
			return err
		}
		if !ds.Has(*d.Driver) {
			return engine.InvalidValue("driver", "motivazione inesistente")
		}
	}
	return d.validate(ctx)
}
