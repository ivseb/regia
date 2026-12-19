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
func MeasureStr(p map[string]any, k string) string               { return pStr(p, k) }
func MeasureBool(p map[string]any, k string) bool                { return pBool(p, k) }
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
	rows, err := tx.Query(ctx, `select id::text, name from options where id::text = any($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		out[id] = name
	}
	return out, rows.Err()
}

// --- celle dei requisiti.

func measureRequirementCells(ctx context.Context, tx pgx.Tx, env MeasureEnv, p map[string]any) (MeasureResult, error) {
	outcome := "verified"
	if pStr(p, "outcome") == "rejected" {
		outcome = "rejected"
	}
	rework := ""
	if pBool(p, "reworked") && outcome == "verified" {
		// Rilavorata: prima della verifica positiva ce n'era una respinta, sulla stessa cella.
		rework = ` and exists (select 1 from requirement_verifications r where r.tenant_id = v.tenant_id and r.requirement_id = v.requirement_id
			and r.impact_id = v.impact_id and r.outcome = 'rejected' and r.verified_at < v.verified_at)`
	}
	from, to := env.periodBounds()
	var n float64
	err := tx.QueryRow(ctx, `select count(*)::float8 from (
		select distinct v.requirement_id, v.impact_id from requirement_verifications v
		where v.outcome = $1 and v.verified_at >= $2 and v.verified_at < $3`+rework+`) c`, outcome, from, to).Scan(&n)
	return MeasureResult{Count: n}, err
}

// --- rilasci in produzione.

func measureProductionReleases(ctx context.Context, tx pgx.Tx, env MeasureEnv, p map[string]any) (MeasureResult, error) {
	from, to := env.periodBounds()
	days := int(math.Max(1, pNum(p, "days", 30)))
	cond := ""
	if pBool(p, "with_incident") {
		// L'incidente è collegato al rilascio, oppure è «causato dal change» del rilascio ed è nato
		// entro i giorni indicati.
		cond = ` and (d.caused_incident_element_id is not null or exists (
			select 1 from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'caused_by_change'
			join elements i on i.tenant_id = r.tenant_id and i.id = r.source_id and i.deleted_at is null
			where i.created_at >= d.started_at and i.created_at < d.started_at + make_interval(days => $3)
			  and r.target_id in (
				select c.request_element_id from changes c where c.tenant_id = d.tenant_id and c.request_element_id is not null
				  and (c.id = d.change_id or c.id in (select rc.change_id from release_changes rc where rc.release_id = d.release_id))
				union select unnest(d.change_element_ids))))`
	}
	q := `select count(*)::float8 from deployments d
		join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production
		where d.status = 'succeeded' and d.started_at >= $1 and d.started_at < $2`
	var n float64
	var err error
	if cond == "" {
		err = tx.QueryRow(ctx, q, from, to).Scan(&n)
	} else {
		err = tx.QueryRow(ctx, q+cond, from, to, days).Scan(&n)
	}
	return MeasureResult{Count: n}, err
}

// --- team.

func measureTeams(ctx context.Context, tx pgx.Tx, _ MeasureEnv, p map[string]any) (MeasureResult, error) {
	role := pStr(p, "with_role")
	var n float64
	err := tx.QueryRow(ctx, `select count(*)::float8 from org_units t where t.kind = 'team' and not t.archived
		and ($1 = '' or exists (select 1 from unit_members m join members p on p.tenant_id = m.tenant_id and p.id = m.member_id
			where m.tenant_id = t.tenant_id and m.unit_id = t.id and p.job_profile = $1
			and (m.valid_to is null or m.valid_to >= current_date)))`, role).Scan(&n)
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
	days := int(math.Max(1, pNum(p, "days", 365)))
	var n float64
	err := tx.QueryRow(ctx, `select count(*)::float8 from elements e
		join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
		where e.deleted_at is null and not e.is_draft and coalesce(a.lifecycle, '') <> 'retired'
		  and (cardinality($1::text[]) = 0 or a.criticality = any($1))
		  and ($2 = '' or exists (
			select 1 from ext_review r
			join review_types rt on rt.tenant_id = r.tenant_id and rt.id = r.review_type_id and rt.key = $2
			join elements re on re.tenant_id = r.tenant_id and re.id = r.element_id and re.deleted_at is null
			where r.stage = 'concluded' and r.superseded_by is null and r.decided_at >= now() - make_interval(days => $3)
			  and (exists (select 1 from ext_impact x where x.tenant_id = r.tenant_id and x.application_id = e.id
					and (r.impact_id = x.element_id or (r.impact_id is null and r.request_id = x.request_id)))
			       or exists (select 1 from ext_work_package w where w.tenant_id = r.tenant_id and w.application_id = e.id
					and w.element_id = r.work_package_id))))`, crit, review, days).Scan(&n)
	return MeasureResult{Count: n}, err
}
