package report

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/internal/reportsql"
)

// Catalogo delle misure degli indicatori. Una misura è una funzione scritta qui, con i suoi
// parametri dichiarati: l'editor li propone, l'utente li compila, il SQL resta nostro. Un indicatore
// nomina una misura per nome; se la misura non è registrata (per esempio perché il modulo che la porta
// non c'è) l'indicatore resta definito e lo stato è «nodata» con la nota «measure_missing».
//
// Punto di estensione: Service.RegisterMeasure. Le misure che dipendono da altri moduli (vulnerabilità,
// progetti, e i test di sicurezza periodici quando arrivano) si registrano da fuori, dal punto dove i
// moduli si collegano, senza che il pacchetto report li importi.

// Tipi dei parametri di una misura, per l'editor.
const (
	ParamText       = "text"        // testo libero
	ParamNumber     = "number"      // numero
	ParamBool       = "bool"        // sì / no
	ParamEnum       = "enum"        // una delle Options
	ParamEnumList   = "enum_list"   // alcune delle Options
	ParamReviewType = "review_type" // un tipo di valutazione dell'organizzazione
	ParamQuery      = "query"       // una ricerca di Regia
)

// MeasureParam è un parametro dichiarato.
type MeasureParam struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`
	Options []string `json:"options,omitempty"`
	Default any      `json:"default,omitempty"`
}

// MeasureEnv è ciò che una misura riceve oltre ai parametri.
type MeasureEnv struct {
	Period Period
	Loc    *time.Location
	Now    time.Time
	// BreakdownField: il campo per cui scomporre, se l'indicatore lo chiede e la misura lo supporta.
	BreakdownField string
}

// MeasureResult è il risultato: un conteggio e, per le misure con un'età, media e massimo.
type MeasureResult struct {
	Count float64
	Avg   *float64
	Max   *float64
	// Parts: il conteggio per valore del campo di scomposizione.
	Parts map[string]float64
}

// Measure è una voce del catalogo.
type Measure struct {
	Name   string
	Params []MeasureParam
	// Breakdown: la misura sa scomporre per un campo.
	Breakdown bool
	// Stock: misura lo stato di adesso, non un flusso nel periodo (il periodo non la limita).
	Stock bool
	// Missing dice quali parametri mancano per poterla calcolare.
	// I parametri sono una mappa libera: ogni misura dichiara i suoi e l'utente li compila nell'indicatore.
	Missing func(params map[string]any) []string
	Run     func(ctx context.Context, tx pgx.Tx, env MeasureEnv, params map[string]any) (MeasureResult, error)
}

type measureCatalog struct {
	mu sync.RWMutex
	m  map[string]Measure
}

// RegisterMeasure aggiunge una misura al catalogo (o ne sostituisce una con lo stesso nome).
func (s *Service) RegisterMeasure(m Measure) {
	s.measures.mu.Lock()
	defer s.measures.mu.Unlock()
	s.measures.m[m.Name] = m
}

// MeasureByName cerca una misura registrata.
func (s *Service) MeasureByName(name string) (Measure, bool) {
	s.measures.mu.RLock()
	defer s.measures.mu.RUnlock()
	m, ok := s.measures.m[name]
	return m, ok
}

// Measures elenca le misure registrate, in ordine di nome.
func (s *Service) Measures() []Measure {
	s.measures.mu.RLock()
	defer s.measures.mu.RUnlock()
	out := make([]Measure, 0, len(s.measures.m))
	for _, m := range s.measures.m {
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b Measure) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// --- Lettura dei parametri (arrivano da JSON: testi, numeri, booleani, elenchi).

func pStr(p map[string]any, k string) string {
	switch v := p[k].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func pBool(p map[string]any, k string) bool {
	switch v := p[k].(type) {
	case bool:
		return v
	case string:
		return v == "true" || v == "1"
	}
	return false
}

func pNum(p map[string]any, k string, def float64) float64 {
	switch v := p[k].(type) {
	case float64:
		return v
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			return f
		}
	}
	return def
}

// pDays legge il parametro «days» (almeno 1) e rifiuta i valori che non entrano in un intero a 32 bit.
func pDays(raw float64) (int32, error) {
	d := math.Max(1, raw)
	if !(d <= math.MaxInt32) {
		return 0, fmt.Errorf("days: %v fuori dall'intervallo ammesso", d)
	}
	return int32(d), nil
}

// PList legge un elenco di valori: un array o un testo separato da virgole.
func PList(p map[string]any, k string) []string {
	var out []string
	switch v := p[k].(type) {
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		out = append(out, v...)
	case string:
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				out = append(out, x)
			}
		}
	}
	return out
}

// Helper per i moduli che registrano misure da fuori.
func MeasureStr(p map[string]any, k string) string { return pStr(p, k) }

// MeasureBool legge dai parametri di una misura il valore booleano della chiave k; per i moduli che registrano
// misure proprie.
func MeasureBool(p map[string]any, k string) bool { return pBool(p, k) }

// MeasureNum legge dai parametri di una misura il numero della chiave k, o def se manca o non è un numero; per
// i moduli che registrano misure proprie.
func MeasureNum(p map[string]any, k string, def float64) float64 { return pNum(p, k, def) }

func (s *Service) registerBuiltinMeasures() {
	reg := func(m Measure) { s.measures.m[m.Name] = m }
	reg(Measure{
		Name: "elements", Breakdown: true,
		Params: []MeasureParam{
			{Key: "query", Kind: ParamQuery},
			{Key: "data", Kind: ParamEnum, Options: []string{"created", "resolved"}, Default: "created"},
		},
		Missing: func(p map[string]any) []string {
			if pStr(p, "query") == "" {
				return []string{"query"}
			}
			return nil
		},
		Run: s.measureElements,
	})
	reg(Measure{
		Name: "requirement_cells",
		Params: []MeasureParam{
			{Key: "outcome", Kind: ParamEnum, Options: []string{"verified", "rejected"}, Default: "verified"},
			{Key: "reworked", Kind: ParamBool},
		},
		Run: measureRequirementCells,
	})
	reg(Measure{
		Name: "production_releases",
		Params: []MeasureParam{
			{Key: "with_incident", Kind: ParamBool},
			{Key: "days", Kind: ParamNumber, Default: 30},
		},
		Run: measureProductionReleases,
	})
	reg(Measure{
		Name: "team", Stock: true,
		Params: []MeasureParam{{Key: "with_role", Kind: ParamText}},
		Run:    measureTeams,
	})
	reg(Measure{
		Name: "applications", Stock: true,
		Params: []MeasureParam{
			{Key: "criticality", Kind: ParamEnumList, Options: []string{"low", "medium", "high", "critical"}},
			{Key: "with_review", Kind: ParamBool},
			{Key: "review_type", Kind: ParamReviewType},
			{Key: "days", Kind: ParamNumber, Default: 365},
		},
		Missing: func(p map[string]any) []string {
			if pBool(p, "with_review") && pStr(p, "review_type") == "" {
				return []string{"review_type"}
			}
			return nil
		},
		Run: measureApplications,
	})
}

// periodBounds sono gli estremi in cui limitare un flusso; senza periodo (adesso) nessun limite.
func (e MeasureEnv) periodBounds() (from, to time.Time) {
	if !e.Period.Bounded() {
		return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), e.Now.AddDate(100, 0, 0)
	}
	return e.Period.bounds(e.Loc)
}

// --- elementi: la ricerca di Regia.

// maxMeasurePages limita la lettura delle pagine della ricerca (200 elementi l'una).
const maxMeasurePages = 100

// noValue è la chiave della scomposizione per gli elementi senza valore nel campo.
const NoValue = "_none"

func (s *Service) measureElements(ctx context.Context, tx pgx.Tx, env MeasureEnv, p map[string]any) (MeasureResult, error) {
	q := pStr(p, "query")
	if env.Period.Bounded() {
		field := "created"
		if pStr(p, "data") == "resolved" {
			field = "resolved"
		}
		from, to := env.Period.Start, env.Period.Last()
		q += fmt.Sprintf(" %s:%s..%s", field, from.Format(time.DateOnly), to.Format(time.DateOnly))
	}
	// L'indicatore conta tutto ciò che l'organizzazione ha, non ciò che vede una persona.
	actor := engine.Actor{Permissions: []string{"*"}}
	res := MeasureResult{Parts: map[string]float64{}}
	raw := map[string]float64{}
	cursor := ""
	for i := 0; i < maxMeasurePages; i++ {
		pg, err := s.eng.Search(ctx, tx, actor, q, 200, cursor)
		if err != nil {
			return res, err
		}
		for _, el := range pg.Items {
			res.Count++
			if env.BreakdownField != "" {
				raw[fieldKey(el.Fields[env.BreakdownField])]++
			}
		}
		if pg.Next == "" {
			break
		}
		cursor = pg.Next
	}
	if env.BreakdownField != "" {
		names, err := optionNames(ctx, tx, raw)
		if err != nil {
			return res, err
		}
		for k, n := range raw {
			label := k
			if nm, ok := names[k]; ok {
				label = nm
			}
			res.Parts[label] += n
		}
	}
	return res, nil
}

// fieldKey porta il valore di un campo a testo: le opzioni sono identificativi, risolti dopo.
func fieldKey(v any) string {
	switch x := v.(type) {
	case nil:
		return NoValue
	case string:
		if strings.TrimSpace(x) == "" {
			return NoValue
		}
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprint(v)
}

// optionNames traduce gli identificativi delle opzioni nei loro nomi.
func optionNames(ctx context.Context, tx pgx.Tx, keys map[string]float64) (map[string]string, error) {
	ids := make([]string, 0, len(keys))
	for k := range keys {
		if len(k) == 36 {
			ids = append(ids, k)
		}
	}
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := reportsql.New(tx).OptionNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, nil
}

// --- celle dei requisiti.

func measureRequirementCells(ctx context.Context, tx pgx.Tx, env MeasureEnv, p map[string]any) (MeasureResult, error) {
	outcome := "verified"
	if pStr(p, "outcome") == "rejected" {
		outcome = "rejected"
	}
	from, to := env.periodBounds()
	// Rilavorata: prima della verifica positiva ce n'era una respinta, sulla stessa cella.
	n, err := reportsql.New(tx).CountRequirementCells(ctx, reportsql.CountRequirementCellsParams{Outcome: outcome, FromAt: from, ToAt: to,
		Reworked: pBool(p, "reworked") && outcome == "verified"})
	return MeasureResult{Count: n}, err
}

// --- rilasci in produzione.

func measureProductionReleases(ctx context.Context, tx pgx.Tx, env MeasureEnv, p map[string]any) (MeasureResult, error) {
	from, to := env.periodBounds()
	days, err := pDays(pNum(p, "days", 30))
	if err != nil {
		return MeasureResult{}, err
	}
	// Con «incidente» il rilascio conta solo se l'incidente è collegato o nato, causato dal change, entro i giorni indicati.
	n, err := reportsql.New(tx).CountProductionReleases(ctx, reportsql.CountProductionReleasesParams{FromAt: from, ToAt: to,
		WithIncident: pBool(p, "with_incident"), Days: days})
	return MeasureResult{Count: n}, err
}

// --- team.

func measureTeams(ctx context.Context, tx pgx.Tx, _ MeasureEnv, p map[string]any) (MeasureResult, error) {
	n, err := reportsql.New(tx).CountTeams(ctx, pStr(p, "with_role"))
	return MeasureResult{Count: n}, err
}

// --- applicazioni.

func measureApplications(ctx context.Context, tx pgx.Tx, _ MeasureEnv, p map[string]any) (MeasureResult, error) {
	crit := PList(p, "criticality")
	if crit == nil {
		crit = []string{}
	}
	review := ""
	if pBool(p, "with_review") {
		review = pStr(p, "review_type")
	}
	days, err := pDays(pNum(p, "days", 365))
	if err != nil {
		return MeasureResult{}, err
	}
	n, err := reportsql.New(tx).CountApplications(ctx, reportsql.CountApplicationsParams{Criticality: crit, ReviewType: review, Days: days})
	return MeasureResult{Count: n}, err
}
