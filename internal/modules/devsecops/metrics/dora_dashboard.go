package metrics

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/metricssql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/i18n"
)

// ---------------------------------------------------------------------------
// Lettura

// MetricCard è una delle quattro metriche di un soggetto.
type MetricCard struct {
	MetricDef
	Value     *float64   `json:"value"`
	Prev      *float64   `json:"prev"`
	Level     string     `json:"level"`
	PrevLevel string     `json:"prev_level"`
	N         int        `json:"n"`
	Series    []SeriesPt `json:"series"`
	Ladder    Ladder     `json:"ladder"`
}

// SeriesPt è un punto della serie di un grafico.
type SeriesPt struct {
	At      time.Time `json:"at"`
	Value   *float64  `json:"value"`
	Level   string    `json:"level,omitempty"`
	Partial bool      `json:"partial,omitempty"`
}

// CompareRow è una riga del confronto tra team (o applicazioni, asset, servizi).
type CompareRow struct {
	ID       string              `json:"id"`
	Name     string              `json:"name"`
	Values   map[string]*float64 `json:"values"`
	Levels   map[string]string   `json:"levels"`
	Level    string              `json:"level"`
	Deploys  int                 `json:"deploys"`
	Attempts int                 `json:"attempts"`
}

// SubjectRef è il soggetto mostrato.
type SubjectRef struct {
	Scope string `json:"scope"`
	ID    string `json:"id"`
	Name  string `json:"name"`
}

// Dashboard è la risposta della pagina «Metriche di consegna».
type Dashboard struct {
	Period       string       `json:"period"`
	Subject      SubjectRef   `json:"subject"`
	Bucket       time.Time    `json:"bucket"` // ultimo periodo concluso, quello dei numeri grandi
	BucketEnd    time.Time    `json:"bucket_end"`
	Current      time.Time    `json:"current"` // periodo in corso
	Metrics      []MetricCard `json:"metrics"`
	Level        string       `json:"level"`
	PrevLevel    string       `json:"prev_level"`
	Compare      []CompareRow `json:"compare"`
	CompareScope string       `json:"compare_scope"`
	Subjects     []SubjectRef `json:"subjects"` // per il selettore dell'ambito scelto
	Computed     bool         `json:"computed"`
	// Empty: l'ambito scelto non ha nessun soggetto con metriche nel periodo.
	Empty      bool       `json:"empty,omitempty"`
	ComputedAt *time.Time `json:"computed_at"`
	// OpenIncidents: incidenti ancora aperti dell'ambito, per spiegare un tempo di ripristino
	// assente (nessun incidente risolto nel periodo, ma uno aperto).
	OpenIncidents int          `json:"open_incidents"`
	Settings      DoraSettings `json:"settings"`
	CanConfigure  bool         `json:"can_configure"`
	// Explain: cosa hanno contato le metriche del periodo (solo con ?explain=1, dora_explain.go).
	Explain *DoraExplain `json:"explain,omitempty"`
}

// subjectName: nome leggibile del soggetto (vuoto se non esiste).
func subjectName(ctx context.Context, tx pgx.Tx, scope, id string) (string, error) {
	var name string
	var err error
	q := metricssql.New(tx)
	switch scope {
	case ScopeTenant:
		return i18n.Phrase(i18n.Lang(ctx), "Tutta l'organizzazione"), nil
	case ScopeTeam:
		name, err = q.DoraTeamName(ctx, id)
	case ScopeService:
		name, err = q.DoraServiceName(ctx, id)
	case ScopeApplication, ScopeAsset:
		name, err = q.DoraElementName(ctx, id)
	default:
		return "", engine.InvalidValue("scope", "ambito non valido")
	}
	if err == pgx.ErrNoRows {
		return "", engine.ErrNotFound
	}
	return name, err
}

// resolveSubject trasforma un riferimento (chiave ARC-3 o id) nell'id del soggetto.
func resolveSubject(ctx context.Context, tx pgx.Tx, scope, ref, tenant string) (string, error) {
	ref = strings.TrimSpace(ref)
	if scope == ScopeTenant || ref == "" {
		return tenant, nil
	}
	if scope == ScopeApplication || scope == ScopeAsset {
		id, _, _, _, err := vulns.ElementRef(ctx, tx, ref)
		return id, err
	}
	return ref, nil
}

func subjectsOf(ctx context.Context, tx pgx.Tx, scope, period string, since time.Time) ([]SubjectRef, error) {
	q := metricssql.New(tx)
	out := []SubjectRef{}
	switch scope {
	case ScopeTeam:
		rows, err := q.DoraTeamSubjects(ctx, metricssql.DoraTeamSubjectsParams{Scope: scope, Period: period, Since: since})
		for _, r := range rows {
			out = append(out, SubjectRef{Scope: scope, ID: r.ID, Name: r.Name})
		}
		return out, err
	case ScopeService:
		rows, err := q.DoraServiceSubjects(ctx, metricssql.DoraServiceSubjectsParams{Scope: scope, Period: period, Since: since})
		for _, r := range rows {
			out = append(out, SubjectRef{Scope: scope, ID: r.ID, Name: r.Name})
		}
		return out, err
	}
	rows, err := q.DoraElementSubjects(ctx, metricssql.DoraElementSubjectsParams{Scope: scope, Period: period, Since: since})
	for _, r := range rows {
		out = append(out, SubjectRef{Scope: scope, ID: r.ID, Name: r.Name})
	}
	return out, err
}

type storedPoint struct {
	key   string
	at    time.Time
	value float64
	dims  doraPointDims
}

func readSeries(ctx context.Context, tx pgx.Tx, scope, subject, period string, since time.Time) (map[time.Time]map[string]storedPoint, error) {
	rows, err := metricssql.New(tx).DoraSeries(ctx, metricssql.DoraSeriesParams{Scope: scope, Subject: subject, Period: period, Since: since})
	if err != nil {
		return nil, err
	}
	out := map[time.Time]map[string]storedPoint{}
	for _, r := range rows {
		q := storedPoint{key: strings.TrimPrefix(r.MetricKey, pointPrefix), at: r.At.UTC(), value: r.Value}
		_ = json.Unmarshal(r.Dims, &q.dims)
		if out[q.at] == nil {
			out[q.at] = map[string]storedPoint{}
		}
		out[q.at][q.key] = q
	}
	return out, nil
}

func levelName(dims doraPointDims) string { return dims.Level }

// Dashboard compone la pagina: quattro numeri dell'ultimo periodo concluso con il confronto
// con il precedente, le serie dei grafici e il confronto tra i soggetti dell'ambito
// compareScope (vuoto: nessun confronto). I punti sono quelli salvati.
func (s *Service) Dashboard(ctx context.Context, tx pgx.Tx, actor engine.Actor, period, scope, ref, compareScope string) (*Dashboard, error) {
	if err := checkDashboardArgs(actor, period, scope, compareScope); err != nil {
		return nil, err
	}
	tenant, err := s.tenantID(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Ambito scelto senza ancora un soggetto (si è appena cambiato l'ambito): si apre il primo
	// che ha metriche nel periodo; se non ce n'è nessuno la pagina lo dice, senza errore.
	if scope != ScopeTenant && strings.TrimSpace(ref) == "" {
		first, empty, err := s.firstSubject(ctx, tx, actor, period, scope)
		if err != nil || empty != nil {
			return empty, err
		}
		ref = first
	}
	subject, err := resolveSubject(ctx, tx, scope, ref, tenant)
	if err != nil {
		return nil, err
	}
	name, err := subjectName(ctx, tx, scope, subject)
	if err != nil {
		return nil, err
	}
	st, err := loadDoraSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	cur := bucketStart(now, period)
	last := prevBucket(cur, period)
	prev := prevBucket(last, period)
	from := windowFrom(now, period, true)
	dash := &Dashboard{Period: period, Subject: SubjectRef{scope, subject, name}, Bucket: last, BucketEnd: cur, Current: cur,
		Metrics: []MetricCard{}, Compare: []CompareRow{}, CompareScope: compareScope, Settings: st, CanConfigure: core.CanConfigure(actor), Subjects: []SubjectRef{}}
	series, err := readSeries(ctx, tx, scope, subject, period, from)
	if err != nil {
		return nil, err
	}
	computed, err := metricssql.New(tx).DoraComputedAt(ctx, period)
	if err != nil {
		return nil, err
	}
	dash.Computed = computed != nil
	dash.ComputedAt = computed
	win := dashWindow{period: period, from: from, cur: cur, last: last, prev: prev}
	for _, m := range Metrics {
		dash.Metrics = append(dash.Metrics, metricCard(ctx, m, st, series, win))
	}
	if restore := dash.Metrics[len(dash.Metrics)-1]; restore.Key == MetricRestore && restore.Value == nil {
		dash.OpenIncidents = s.openIncidentsOf(ctx, tx, st, tenant, scope, subject, period, last)
	}
	dash.Level = levelName(series[last][metricLevel].dims)
	dash.PrevLevel = levelName(series[prev][metricLevel].dims)

	scopeSel := scope
	if compareScope != "" {
		scopeSel = compareScope
	}
	if scopeSel != ScopeTenant {
		if dash.Subjects, err = subjectsOf(ctx, tx, scopeSel, period, from); err != nil {
			return nil, err
		}
	}
	if compareScope != "" {
		if dash.Compare, err = s.compare(ctx, tx, compareScope, period, last, st); err != nil {
			return nil, err
		}
	}
	return dash, nil
}

func checkDashboardArgs(actor engine.Actor, period, scope, compareScope string) error {
	if !actor.Has(core.PermRead) {
		return engine.ErrForbidden
	}
	if !validPeriod(period) {
		return engine.InvalidValue("period", "periodo non valido (week, month, quarter)")
	}
	if !validScope(scope) {
		return engine.InvalidValue("scope", "ambito non valido")
	}
	if compareScope != "" && (!validScope(compareScope) || compareScope == ScopeTenant) {
		return engine.InvalidValue("compare", "ambito del confronto non valido")
	}
	return nil
}

// firstSubject restituisce il primo soggetto con metriche nel periodo; se non ce n'è nessuno
// restituisce la pagina vuota da mostrare.
func (s *Service) firstSubject(ctx context.Context, tx pgx.Tx, actor engine.Actor, period, scope string) (string, *Dashboard, error) {
	subs, err := subjectsOf(ctx, tx, scope, period, windowFrom(s.NowUTC(), period, true))
	if err != nil {
		return "", nil, err
	}
	if len(subs) == 0 {
		st, err := loadDoraSettings(ctx, tx)
		if err != nil {
			return "", nil, err
		}
		return "", &Dashboard{Period: period, Subject: SubjectRef{Scope: scope}, Metrics: []MetricCard{}, Compare: []CompareRow{},
			Settings: st, CanConfigure: core.CanConfigure(actor), Subjects: []SubjectRef{}, Computed: true, Empty: true}, nil
	}
	return subs[0].ID, nil, nil
}

// dashWindow raccoglie gli istanti che delimitano la finestra della pagina: inizio delle serie,
// periodo in corso, ultimo concluso e quello prima.
type dashWindow struct {
	period                string
	from, cur, last, prev time.Time
}

func metricCard(ctx context.Context, m MetricDef, st DoraSettings, series map[time.Time]map[string]storedPoint, w dashWindow) MetricCard {
	period, from, cur, last, prev := w.period, w.from, w.cur, w.last, w.prev
	m.Name, m.Unit, m.Hint = i18n.Phrase(i18n.Lang(ctx), m.Name), i18n.Phrase(i18n.Lang(ctx), m.Unit), i18n.Phrase(i18n.Lang(ctx), m.Hint)
	c := MetricCard{MetricDef: m, Series: []SeriesPt{}, Ladder: st.Thresholds[m.Key]}
	for b := from; !b.After(cur); b = bucketEnd(b, period) {
		pt := SeriesPt{At: b, Partial: b.Equal(cur)}
		if p, ok := series[b][m.Key]; ok {
			v := p.value
			pt.Value, pt.Level = &v, levelName(p.dims)
		}
		c.Series = append(c.Series, pt)
	}
	if p, ok := series[last][m.Key]; ok {
		v := p.value
		c.Value, c.Level = &v, levelName(p.dims)
		if n := p.dims.Attempts; n != nil && m.Key == MetricFailure {
			c.N = *n
		} else if n := p.dims.N; n != nil {
			c.N = *n
		} else if n := p.dims.Deploys; n != nil {
			c.N = *n
		}
	}
	if p, ok := series[prev][m.Key]; ok {
		v := p.value
		c.Prev, c.PrevLevel = &v, levelName(p.dims)
	}
	return c
}

// openIncidentsOf conta gli incidenti ancora aperti del soggetto quando il tempo di ripristino non ha valore.
func (s *Service) openIncidentsOf(ctx context.Context, tx pgx.Tx, st DoraSettings, tenant, scope, subject, period string, last time.Time) int {
	open := 0
	win := time.Duration(st.FailureWindowHours) * time.Hour
	if data, err := loadDora(ctx, tx, last.Add(-90*24*time.Hour), bucketEnd(last, period).Add(win), ""); err == nil {
		data.analyze(st)
		if ev := data.bySubject(tenant)[Subject{scope, subject}]; ev != nil {
			for _, in := range ev.incidents {
				if in.ResolvedAt == nil {
					open++
				}
			}
		}
	}
	return open
}

func (s *Service) compare(ctx context.Context, tx pgx.Tx, scope, period string, at time.Time, st DoraSettings) ([]CompareRow, error) {
	subs, err := subjectsOf(ctx, tx, scope, period, at)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, x := range subs {
		names[x.ID] = x.Name
	}
	points, err := metricssql.New(tx).DoraComparePoints(ctx, metricssql.DoraComparePointsParams{Scope: scope, Period: period, At: at})
	if err != nil {
		return nil, err
	}
	byID := map[string]*CompareRow{}
	for _, p := range points {
		id := p.ID
		if names[id] == "" {
			continue
		}
		r := byID[id]
		if r == nil {
			r = &CompareRow{ID: id, Name: names[id], Values: map[string]*float64{}, Levels: map[string]string{}}
			byID[id] = r
		}
		var dims doraPointDims
		_ = json.Unmarshal(p.Dims, &dims)
		key := strings.TrimPrefix(p.MetricKey, pointPrefix)
		if key == metricLevel {
			r.Level = levelName(dims)
			continue
		}
		v := p.Value
		r.Values[key], r.Levels[key] = &v, levelName(dims)
		if n := dims.Deploys; n != nil {
			r.Deploys = *n
		}
		if n := dims.Attempts; n != nil {
			r.Attempts = *n
		}
	}
	out := make([]CompareRow, 0, len(byID))
	for _, r := range byID {
		out = append(out, *r)
	}
	sortCompare(out)
	return out, nil
}

func sortCompare(rows []CompareRow) {
	rank := func(l string) int {
		for i, n := range Levels {
			if n == l {
				return i
			}
		}
		return -1
	}
	// Livello migliore prima, poi per numero di deploy e nome.
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0; j-- {
			a, b := rows[j-1], rows[j]
			if rank(a.Level) < rank(b.Level) || (rank(a.Level) == rank(b.Level) && (a.Deploys < b.Deploys || (a.Deploys == b.Deploys && a.Name > b.Name))) {
				rows[j-1], rows[j] = rows[j], rows[j-1]
			} else {
				break
			}
		}
	}
}
