package charts

import (
	"slices"
	"strconv"
	"time"

	"regia/internal/engine"
)

// Fonti di un grafico.
const (
	SourceRequests        = "requests"
	SourceVulnerabilities = "vulnerabilities"
)

// Misure: quante sono, quanto budget chiedono, da quanti giorni sono aperte in media.
const (
	MeasureCount  = "count"
	MeasureBudget = "budget"
	MeasureAge    = "age"
)

// Raggruppamenti.
const (
	ByPhase       = "phase"
	ByTeam        = "team"
	ByUnit        = "unit"
	ByMonth       = "month"
	ByApplication = "application"
	BySeverity    = "severity"
)

// MaxItems è il massimo di voci elencate accanto a un grafico.
const MaxItems = 50

// MaxMonths è il massimo di mesi mostrati: ciò che è più vecchio si somma nel gruppo EarlierMonths.
const MaxMonths = 24

// EarlierMonths è la chiave del gruppo con ciò che è arrivato prima dei mesi mostrati.
const EarlierMonths = "earlier"

const monthFormat = "2006-01"

// allowed sono le combinazioni che ogni fonte sa calcolare.
var allowed = map[string]struct{ measures, groups []string }{
	SourceRequests: {
		measures: []string{MeasureCount, MeasureBudget, MeasureAge},
		groups:   []string{ByPhase, ByTeam, ByUnit, ByMonth},
	},
	SourceVulnerabilities: {
		measures: []string{MeasureCount, MeasureAge},
		groups:   []string{ByApplication, BySeverity, ByTeam, ByMonth},
	},
}

// Spec è un grafico: che cosa conta e come. Filter è l'unità richiedente (richieste) o l'applicazione
// (vulnerabilità) a cui si limita; Pick è il gruppo scelto, che restringe solo le voci elencate. Picked
// distingue «nessun gruppo scelto» dal gruppo senza nome, che ha la chiave vuota.
type Spec struct {
	Source  string
	Measure string
	By      string
	Filter  string
	Pick    string
	Picked  bool
}

// Validate controlla che la fonte sappia calcolare misura e raggruppamento.
func (s Spec) Validate() error {
	a, ok := allowed[s.Source]
	if !ok {
		return engine.InvalidValue("source", "fonte non valida (requests, vulnerabilities)")
	}
	if !slices.Contains(a.measures, s.Measure) {
		return engine.InvalidValue("measure", "misura non valida per questa fonte")
	}
	if !slices.Contains(a.groups, s.By) {
		return engine.InvalidValue("by", "raggruppamento non valido per questa fonte")
	}
	if s.Filter != "" && !engine.IsUUID(s.Filter) {
		return engine.InvalidValue("filter", "filtro non valido")
	}
	return nil
}

// Group è un valore del grafico. Label è vuota per ciò che non ha un gruppo (nessun team, nessuna
// unità) e quando il nome lo dà l'interfaccia (mesi, gravità).
type Group struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Value: un numero, un importo in centesimi o una media in giorni, secondo la misura.
	Value float64 `json:"value"`
	Count int     `json:"count"`
}

// Item è una voce da cui nasce il valore: la richiesta o la vulnerabilità, con il suo contributo.
type Item struct {
	ID    string  `json:"id"`
	Ref   string  `json:"ref"`
	Title string  `json:"title"`
	Note  string  `json:"note"`
	Value float64 `json:"value"`
}

// Option è una scelta del filtro.
type Option struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Data è il grafico calcolato per chi lo guarda. Total è il valore complessivo e Count quante voci
// conta; ItemCount quante sono quelle del gruppo scelto (tutte, senza scelta), di cui Items elenca le
// prime. Overlap avverte che una voce può stare in più gruppi, quindi la loro somma supera il totale.
type Data struct {
	Groups    []Group  `json:"groups"`
	Total     float64  `json:"total"`
	Count     int      `json:"count"`
	Items     []Item   `json:"items"`
	ItemCount int      `json:"item_count"`
	Filters   []Option `json:"filters"`
	Overlap   bool     `json:"overlap"`
}

// FillMonths mette in ordine i gruppi per mese fino a quello corrente: i mesi senza voci valgono zero,
// così una linea non li salta. In testa sta EarlierMonths, se c'è.
func FillMonths(groups []Group, today time.Time) []Group {
	out := []Group{}
	if len(groups) == 0 {
		return out
	}
	byKey := map[string]Group{}
	first := today.Format(monthFormat)
	for _, g := range groups {
		byKey[g.Key] = g
		if g.Key != EarlierMonths {
			first = min(first, g.Key)
		}
	}
	if g, ok := byKey[EarlierMonths]; ok {
		out = append(out, g)
		first = MonthStart(today)
	}
	start, err := time.Parse(monthFormat, first)
	if err != nil {
		return groups
	}
	for m := start; m.Format(monthFormat) <= today.Format(monthFormat); m = m.AddDate(0, 1, 0) {
		g := byKey[m.Format(monthFormat)]
		g.Key = m.Format(monthFormat)
		out = append(out, g)
	}
	return out
}

// MonthStart è il primo mese mostrato (AAAA-MM): ciò che viene prima sta nel gruppo EarlierMonths.
func MonthStart(today time.Time) string {
	return time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -MaxMonths+1, 0).Format(monthFormat)
}

// MonthRange traduce un mese (AAAA-MM) o EarlierMonths negli estremi [da, a) nel fuso indicato; l'inizio
// di EarlierMonths è lo zero di time.Time.
func MonthRange(key string, today time.Time, loc *time.Location) (from, to time.Time, err error) {
	month := key
	if key == EarlierMonths {
		month = MonthStart(today)
	}
	t, err := time.Parse(monthFormat, month)
	if err != nil {
		return from, to, engine.InvalidValue("pick", "mese non valido: "+strconv.Quote(key))
	}
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	if key == EarlierMonths {
		return from, start, nil
	}
	return start, start.AddDate(0, 1, 0), nil
}
