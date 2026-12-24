package charts

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"regia/internal/engine"
)

// Fonti di un grafico.
const (
	SourceRequests        = "requests"
	SourceVulnerabilities = "vulnerabilities"
	SourceProjects        = "projects"
	SourceReleases        = "releases"
	SourceHours           = "hours"
)

// Misure.
const (
	MeasureCount  = "count"  // quante sono
	MeasureBudget = "budget" // il budget richiesto, in centesimi
	MeasureAge    = "age"    // da quanti giorni sono aperte, in media
	MeasureLate   = "late"   // di quanti giorni lavorativi slittano, in media
	MeasureSpent  = "spent"  // la percentuale del budget approvato già spesa
	MeasureFailed = "failed" // la percentuale di quelli andati male
	MeasureHours  = "hours"  // i minuti registrati
	// MeasureEstimate è la percentuale della stima già usata.
	MeasureEstimate = "estimate"
	MeasureCost     = "cost" // il costo delle ore, in centesimi
)

// Raggruppamenti.
const (
	ByPhase       = "phase"
	ByTeam        = "team"
	ByUnit        = "unit"
	ByMonth       = "month"
	ByApplication = "application"
	BySeverity    = "severity"
	ByType        = "type"
	BySignal      = "signal"
	ByProject     = "project"
	ByProgram     = "program"
	ByManager     = "manager"
	ByOutcome     = "outcome"
	ByPerson      = "person"
	ByRequest     = "request"
)

// MaxItems è il massimo di voci elencate accanto a un grafico.
const MaxItems = 50

// MaxMonths è il massimo di mesi mostrati: ciò che è più vecchio si somma nel gruppo EarlierMonths.
const MaxMonths = 24

// EarlierMonths è la chiave del gruppo con ciò che è arrivato prima dei mesi mostrati.
const EarlierMonths = "earlier"

// LaterMonths è la chiave del gruppo con ciò che finisce dopo i mesi mostrati.
const LaterMonths = "later"

const monthFormat = "2006-01"

// periods sono i mesi che si possono guardare nelle fonti che contano ciò che è successo in un periodo.
var periods = []int{1, 3, 6, 12}

// choices sono le combinazioni che una fonte sa calcolare.
type choices struct {
	measures, groups []string
	// without: per una misura, i raggruppamenti che non hanno senso.
	without map[string][]string
	// period: la fonte conta ciò che è successo negli ultimi mesi, non ciò che è aperto adesso.
	period bool
}

var allowed = map[string]choices{
	SourceRequests: {
		measures: []string{MeasureCount, MeasureBudget, MeasureAge},
		groups:   []string{ByPhase, ByTeam, ByUnit, ByMonth},
	},
	SourceVulnerabilities: {
		measures: []string{MeasureCount, MeasureAge},
		groups:   []string{ByApplication, BySeverity, ByType, ByTeam, ByMonth},
	},
	SourceProjects: {
		measures: []string{MeasureCount, MeasureLate, MeasureSpent},
		groups:   []string{BySignal, ByProject, ByProgram, ByManager, ByMonth},
	},
	SourceReleases: {
		measures: []string{MeasureCount, MeasureFailed},
		groups:   []string{ByMonth, ByApplication, ByTeam, ByOutcome},
		without:  map[string][]string{MeasureFailed: {ByOutcome}},
		period:   true,
	},
	// La stima è dell'attività intera: divisa per mese o per persona si conterebbe più volte.
	SourceHours: {
		measures: []string{MeasureHours, MeasureEstimate, MeasureCost},
		groups:   []string{ByRequest, ByTeam, ByPerson, ByMonth},
		without:  map[string][]string{MeasureEstimate: {ByMonth, ByPerson}},
		period:   true,
	},
}

// Spec è un grafico: che cosa conta e come. Filter è l'unità richiedente (richieste), l'applicazione
// (vulnerabilità, rilasci), il programma (progetti) o il team (ore) a cui si limita; Months quanti mesi guarda,
// compreso quello in corso, nelle fonti che hanno un periodo; Pick è il gruppo scelto, che restringe solo le voci elencate. Picked
// distingue «nessun gruppo scelto» dal gruppo senza nome, che ha la chiave vuota.
type Spec struct {
	Source  string
	Measure string
	By      string
	Filter  string
	Months  int
	Pick    string
	Picked  bool
}

// Validate controlla che la fonte sappia calcolare misura e raggruppamento.
func (s Spec) Validate() error {
	a, ok := allowed[s.Source]
	if !ok {
		return engine.InvalidValue("source", "fonte non valida (requests, vulnerabilities, projects, releases, hours)")
	}
	if !slices.Contains(a.measures, s.Measure) {
		return engine.InvalidValue("measure", "misura non valida per questa fonte")
	}
	if !slices.Contains(a.groups, s.By) || slices.Contains(a.without[s.Measure], s.By) {
		return engine.InvalidValue("by", "raggruppamento non valido per questa fonte")
	}
	if a.period && !slices.Contains(periods, s.Months) {
		return engine.InvalidValue("months", "periodo non valido (1, 3, 6 o 12 mesi)")
	}
	if s.Filter != "" && !engine.IsUUID(s.Filter) {
		return engine.InvalidValue("filter", "filtro non valido")
	}
	return nil
}

// share dice se la misura è una percentuale: la parte e l'intero vanno mostrati con lei.
func (s Spec) share() bool {
	return slices.Contains([]string{MeasureSpent, MeasureFailed, MeasureEstimate}, s.Measure)
}

// PeriodStart è il primo giorno del periodo: con un mese solo, il primo del mese in corso.
func (s Spec) PeriodStart(today time.Time) time.Time {
	return time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1-s.Months, 0)
}

// Group è un valore del grafico. Label è vuota per ciò che non ha un gruppo (nessun team, nessuna
// unità) e quando il nome lo dà l'interfaccia (mesi, gravità).
type Group struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Value: un numero, un importo in centesimi, una media in giorni, dei minuti o una percentuale, secondo la misura.
	Value float64 `json:"value"`
	Count int     `json:"count"`
	// Part e Whole: la parte e l'intero di una percentuale (centesimi, minuti o quanti sono).
	Part  float64 `json:"part,omitempty"`
	Whole float64 `json:"whole,omitempty"`
}

// Item è una voce da cui nasce il valore, con il suo contributo. Day (AAAA-MM-GG) è la data che la distingue
// quando il contributo di ognuna è uno: la fine di un progetto, il giorno di un rilascio.
type Item struct {
	ID    string  `json:"id"`
	Ref   string  `json:"ref"`
	Title string  `json:"title"`
	Note  string  `json:"note"`
	Value float64 `json:"value"`
	Day   string  `json:"day,omitempty"`
	// Page è la scheda di un rilascio: vuota se non ne ha una.
	Page string `json:"page,omitempty"`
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
	Part      float64  `json:"part,omitempty"`
	Whole     float64  `json:"whole,omitempty"`
	// Scope: di chi sono le ore contate (all, team, own).
	Scope string `json:"scope,omitempty"`
	// Locked: le misure di questa fonte che chi guarda non può leggere.
	Locked []string `json:"locked,omitempty"`
	// Partial: le voci erano troppe e le più piccole non sono contate.
	Partial bool `json:"partial,omitempty"`
	// Unpriced: i minuti senza tariffa, che il costo non comprende.
	Unpriced float64 `json:"unpriced,omitempty"`
}

// FillMonths mette in ordine i gruppi per mese fino a quello corrente: i mesi senza voci valgono zero,
// così una linea non li salta. In testa sta EarlierMonths, se c'è.
func FillMonths(groups []Group, today time.Time) []Group {
	return spreadMonths(groups, layout{floor: MonthStart(today), last: today.Format(monthFormat)})
}

// spreadMonths mette in fila i mesi da first a last, anche quelli senza voci; un estremo vuoto è il primo o
// l'ultimo mese che ne ha, ma con EarlierMonths si parte sempre da floor. EarlierMonths sta in testa, LaterMonths e ciò che non ha una data in coda.
func spreadMonths(groups []Group, l layout) []Group {
	out, tail := []Group{}, []Group{}
	byKey := map[string]Group{}
	lo, hi := "", ""
	for _, g := range groups {
		switch g.Key {
		case EarlierMonths:
			out = append(out, g)
			l.first = l.floor
		case LaterMonths:
			tail = append([]Group{g}, tail...)
		case "":
			tail = append(tail, g)
		default:
			byKey[g.Key] = g
			if lo == "" || g.Key < lo {
				lo = g.Key
			}
			hi = max(hi, g.Key)
		}
	}
	start, err := time.Parse(monthFormat, cmp.Or(l.first, lo))
	end := cmp.Or(l.last, hi)
	if len(groups) == 0 || err != nil || end == "" {
		return append(out, tail...)
	}
	for m := start; m.Format(monthFormat) <= end; m = m.AddDate(0, 1, 0) {
		g := byKey[m.Format(monthFormat)]
		g.Key = m.Format(monthFormat)
		out = append(out, g)
	}
	return append(out, tail...)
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
