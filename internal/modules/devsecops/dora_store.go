package devsecops

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/metricssql"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/telemetry"
)

// RecomputeReport dice quanto è stato calcolato.
type RecomputeReport struct {
	Points  int       `json:"points"`
	Deploys int       `json:"deploys"`
	Incidnt int       `json:"incidents"`
	At      time.Time `json:"at"`
}

func (s *Service) tenantID(ctx context.Context, tx pgx.Tx) (string, error) {
	return metricssql.New(tx).TenantID(ctx)
}

// RecomputeDora ricalcola e salva i punti dei periodi (tutta la finestra se full, altrimenti il
// periodo in corso e il precedente). Sostituisce i punti dora.* della finestra.
func (s *Service) RecomputeDora(ctx context.Context, tx pgx.Tx, full bool) (RecomputeReport, error) {
	now := s.NowUTC()
	rep := RecomputeReport{At: now}
	st, err := loadDoraSettings(ctx, tx)
	if err != nil {
		return rep, err
	}
	tenant, err := s.tenantID(ctx, tx)
	if err != nil {
		return rep, err
	}
	// Dati: dall'inizio della finestra più lunga, con un margine per i rollback.
	from := now
	for _, p := range periods {
		if f := windowFrom(now, p, full); f.Before(from) {
			from = f
		}
	}
	data, err := loadDora(ctx, tx, from.Add(-90*24*time.Hour), now.Add(time.Minute), "")
	if err != nil {
		return rep, err
	}
	data.analyze(st)
	rep.Deploys, rep.Incidnt = len(data.deploys), len(data.incidents)
	pts := data.computePoints(tenant, st, now, full)
	for _, p := range periods {
		if err := metricssql.New(tx).DoraPointsDelete(ctx, metricssql.DoraPointsDeleteParams{Period: p, FromAt: windowFrom(now, p, full)}); err != nil {
			return rep, err
		}
	}
	for len(pts) > 0 {
		n := min(len(pts), 4000)
		if err := insertPoints(ctx, tx, pts[:n]); err != nil {
			return rep, err
		}
		pts = pts[n:]
	}
	rep.Points = 0
	if n, err := metricssql.New(tx).DoraPointsCount(ctx); err == nil {
		rep.Points = int(n)
	}
	return rep, nil
}

func insertPoints(ctx context.Context, tx pgx.Tx, pts []Point) error {
	n := len(pts)
	scope, subj, period, key, dims := make([]string, n), make([]string, n), make([]string, n), make([]string, n), make([]string, n)
	at, val := make([]pgtype.Timestamptz, n), make([]float64, n)
	for i, p := range pts {
		scope[i], subj[i], period[i], key[i], at[i], val[i] = p.Subject.Scope, p.Subject.ID, p.Period, p.Key, pgtype.Timestamptz{Time: p.At, Valid: true}, p.Value
		raw, _ := json.Marshal(p.Dims)
		dims[i] = string(raw)
	}
	return metricssql.New(tx).DoraPointsInsert(ctx, metricssql.DoraPointsInsertParams{Keys: key, Scopes: scope, Subjects: subj, Periods: period, Ats: at, Vals: val, Dims: dims})
}

// Recompute ricalcola i punti (ricalcolo a richiesta: tutta la finestra), con
// devsecops.admin o tenant.admin.
func (s *Service) Recompute(ctx context.Context, tx pgx.Tx, actor engine.Actor) (RecomputeReport, error) {
	if !CanConfigure(actor) {
		return RecomputeReport{}, engine.ErrForbidden
	}
	rep, err := s.RecomputeDora(ctx, tx, true)
	if err != nil {
		return rep, err
	}
	return rep, AuditEvent(ctx, tx, actor, "devsecops.dora_recompute", "metric_points", "", map[string]any{"points": rep.Points, "deploys": rep.Deploys, "incidents": rep.Incidnt})
}

// RecomputeTenant è il ricalcolo del job per un tenant già in transazione.
func (s *Service) RecomputeTenant(ctx context.Context, tx pgx.Tx, full bool) (RecomputeReport, error) {
	return s.RecomputeDora(ctx, tx, full)
}

// RunDora ricalcola ogni ora i punti del periodo in corso e del precedente per i tenant con
// servizi; una volta al giorno (e al primo avvio) tutta la finestra.
func (s *Service) RunDora(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	lastFull := time.Time{}
	run := func() {
		finish := telemetry.Job(ctx, "dora")
		total := 0
		var failed error
		defer func() { finish(total, failed) }()
		full := s.NowUTC().Sub(lastFull) >= 23*time.Hour
		tenants, err := metricssql.New(d.Owner).DoraTenants(ctx)
		if err != nil {
			failed = err
			log.Warn("metriche DORA: elenco dei tenant", "error", err)
			return
		}
		for _, t := range tenants {
			count := 0
			err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
				rep, err := s.RecomputeDora(ctx, tx, full)
				if err == nil {
					count = rep.Points
					log.Debug("metriche DORA ricalcolate", "tenant", t, "points", rep.Points, "full", full)
				}
				return err
			})
			if err != nil {
				failed = err
				log.Warn("metriche DORA: ricalcolo", "tenant", t, "error", err)
			} else {
				total += count
			}
		}
		if full {
			lastFull = s.NowUTC()
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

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

// ResolveSubject trasforma un riferimento (chiave ARC-3 o id) nell'id del soggetto.
func resolveSubject(ctx context.Context, tx pgx.Tx, scope, ref, tenant string) (string, error) {
	ref = strings.TrimSpace(ref)
	if scope == ScopeTenant || ref == "" {
		return tenant, nil
	}
	if scope == ScopeApplication || scope == ScopeAsset {
		id, _, _, _, err := ElementRef(ctx, tx, ref)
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
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	if !validPeriod(period) {
		return nil, engine.InvalidValue("period", "periodo non valido (week, month, quarter)")
	}
	if !validScope(scope) {
		return nil, engine.InvalidValue("scope", "ambito non valido")
	}
	if compareScope != "" && (!validScope(compareScope) || compareScope == ScopeTenant) {
		return nil, engine.InvalidValue("compare", "ambito del confronto non valido")
	}
	tenant, err := s.tenantID(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Ambito scelto senza ancora un soggetto (si è appena cambiato l'ambito): si apre il primo
	// che ha metriche nel periodo; se non ce n'è nessuno la pagina lo dice, senza errore.
	if scope != ScopeTenant && strings.TrimSpace(ref) == "" {
		subs, err := subjectsOf(ctx, tx, scope, period, windowFrom(s.NowUTC(), period, true))
		if err != nil {
			return nil, err
		}
		if len(subs) == 0 {
			st, err := loadDoraSettings(ctx, tx)
			if err != nil {
				return nil, err
			}
			return &Dashboard{Period: period, Subject: SubjectRef{Scope: scope}, Metrics: []MetricCard{}, Compare: []CompareRow{},
				Settings: st, CanConfigure: CanConfigure(actor), Subjects: []SubjectRef{}, Computed: true, Empty: true}, nil
		}
		ref = subs[0].ID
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
		Metrics: []MetricCard{}, Compare: []CompareRow{}, CompareScope: compareScope, Settings: st, CanConfigure: CanConfigure(actor), Subjects: []SubjectRef{}}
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
	for _, m := range Metrics {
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
		dash.Metrics = append(dash.Metrics, c)
	}
	if restore := dash.Metrics[len(dash.Metrics)-1]; restore.Key == MetricRestore && restore.Value == nil {
		win := time.Duration(st.FailureWindowHours) * time.Hour
		if data, err := loadDora(ctx, tx, last.Add(-90*24*time.Hour), bucketEnd(last, period).Add(win), ""); err == nil {
			data.analyze(st)
			if ev := data.bySubject(tenant)[Subject{scope, subject}]; ev != nil {
				for _, in := range ev.incidents {
					if in.ResolvedAt == nil {
						dash.OpenIncidents++
					}
				}
			}
		}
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

// ---------------------------------------------------------------------------
// Approfondimento: i rilasci e gli incidenti che compongono un numero

// Drill è l'elenco che sta dietro ai numeri di un soggetto in un periodo.
type Drill struct {
	Subject   SubjectRef        `json:"subject"`
	Period    string            `json:"period"`
	Start     time.Time         `json:"start"`
	End       time.Time         `json:"end"`
	Values    Values            `json:"values"`
	Levels    map[string]string `json:"levels"`
	Deploys   []*DeployRow      `json:"deploys"`
	Incidents []*IncidentRow    `json:"incidents"`
}

// Drilldown ricalcola dal dato grezzo un periodo di un soggetto e ne elenca i deploy (con il
// motivo del fallimento e l'inizio del lead time) e gli incidenti.
func (s *Service) Drilldown(ctx context.Context, tx pgx.Tx, actor engine.Actor, period, scope, ref string, at time.Time) (*Drill, error) {
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	if !validPeriod(period) || !validScope(scope) {
		return nil, engine.InvalidCode("validation.devsecops.dora_period_invalid", "period", "periodo o ambito non validi")
	}
	tenant, err := s.tenantID(ctx, tx)
	if err != nil {
		return nil, err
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
	start := bucketStart(at, period)
	end := bucketEnd(start, period)
	win := time.Duration(st.FailureWindowHours) * time.Hour
	data, err := loadDora(ctx, tx, start.Add(-90*24*time.Hour), end.Add(win), "")
	if err != nil {
		return nil, err
	}
	data.analyze(st)
	ev := data.bySubject(tenant)[Subject{scope, subject}]
	if ev == nil {
		ev = &events{}
	}
	d := &Drill{Subject: SubjectRef{scope, subject, name}, Period: period, Start: start, End: end, Deploys: []*DeployRow{}, Incidents: []*IncidentRow{}}
	d.Values = calcValues(ev.deploys, ev.incidents, start, end, s.NowUTC())
	lv, _ := d.Values.Levels(st.Thresholds)
	d.Levels = map[string]string{}
	for k, l := range lv {
		d.Levels[k] = Levels[l]
	}
	for _, y := range ev.deploys {
		if !y.At.Before(start) && y.At.Before(end) {
			d.Deploys = append(d.Deploys, y)
		}
	}
	for _, in := range ev.incidents {
		if !in.DetectedAt.Before(start) && in.DetectedAt.Before(end) {
			d.Incidents = append(d.Incidents, in)
		}
	}
	// Più recenti prima.
	for i, j := 0, len(d.Deploys)-1; i < j; i, j = i+1, j-1 {
		d.Deploys[i], d.Deploys[j] = d.Deploys[j], d.Deploys[i]
	}
	return d, nil
}

// ---------------------------------------------------------------------------
// Anteprima delle impostazioni

// PreviewRow confronta i livelli di un soggetto con le impostazioni attuali e con quelle proposte.
type PreviewRow struct {
	Scope    string              `json:"scope"`
	ID       string              `json:"id"`
	Name     string              `json:"name"`
	Current  map[string]*float64 `json:"current"`
	Proposed map[string]*float64 `json:"proposed"`
	CurLevel map[string]string   `json:"current_levels"`
	NewLevel map[string]string   `json:"proposed_levels"`
	CurAll   string              `json:"current_level"`
	NewAll   string              `json:"proposed_level"`
	Changed  bool                `json:"changed"`
}

// Preview mostra, sull'ultimo periodo concluso, che cosa cambierebbe nelle soglie e nei criteri
// di fallimento proposti per il tenant, i team e le applicazioni. Non salva nulla.
func (s *Service) Preview(ctx context.Context, tx pgx.Tx, actor engine.Actor, period string, proposed DoraSettings) ([]PreviewRow, error) {
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if !validPeriod(period) {
		return nil, engine.InvalidValue("period", "periodo non valido")
	}
	proposed, err := proposed.normalize()
	if err != nil {
		return nil, err
	}
	cur, err := loadDoraSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	tenant, err := s.tenantID(ctx, tx)
	if err != nil {
		return nil, err
	}
	now := s.NowUTC()
	end := bucketStart(now, period)
	start := prevBucket(end, period)
	maxWin := max(cur.FailureWindowHours, proposed.FailureWindowHours)
	data, err := loadDora(ctx, tx, start.Add(-90*24*time.Hour), end.Add(time.Duration(maxWin)*time.Hour), "")
	if err != nil {
		return nil, err
	}
	run := func(st DoraSettings) map[Subject]Values {
		data.analyze(st)
		out := map[Subject]Values{}
		for sub, ev := range data.bySubject(tenant) {
			if sub.Scope == ScopeService || sub.Scope == ScopeAsset {
				continue
			}
			out[sub] = calcValues(ev.deploys, ev.incidents, start, end, now)
		}
		return out
	}
	a := run(cur)
	b := run(proposed)
	rows := []PreviewRow{}
	for sub, va := range a {
		vb := b[sub]
		if va.Attempts == 0 && va.MTTRN == 0 && vb.Attempts == 0 && vb.MTTRN == 0 {
			continue
		}
		r := PreviewRow{Scope: sub.Scope, ID: sub.ID, Current: map[string]*float64{}, Proposed: map[string]*float64{},
			CurLevel: map[string]string{}, NewLevel: map[string]string{}}
		la, oa := va.Levels(cur.Thresholds)
		lb, ob := vb.Levels(proposed.Thresholds)
		for _, m := range Metrics {
			r.Current[m.Key], r.Proposed[m.Key] = va.Get(m.Key), vb.Get(m.Key)
			if l, ok := la[m.Key]; ok {
				r.CurLevel[m.Key] = Levels[l]
			}
			if l, ok := lb[m.Key]; ok {
				r.NewLevel[m.Key] = Levels[l]
			}
		}
		if oa >= 0 {
			r.CurAll = Levels[oa]
		}
		if ob >= 0 {
			r.NewAll = Levels[ob]
		}
		r.Changed = r.CurAll != r.NewAll
		if r.Name, err = subjectName(ctx, tx, sub.Scope, sub.ID); err != nil {
			continue
		}
		rows = append(rows, r)
	}
	// Prima il tenant, poi i team, poi le applicazioni; i cambiati davanti.
	order := map[string]int{ScopeTenant: 0, ScopeTeam: 1, ScopeApplication: 2}
	for i := 1; i < len(rows); i++ {
		for j := i; j > 0; j-- {
			x, y := rows[j-1], rows[j]
			if order[x.Scope] > order[y.Scope] || (x.Scope == y.Scope && ((!x.Changed && y.Changed) || (x.Changed == y.Changed && x.Name > y.Name))) {
				rows[j-1], rows[j] = rows[j], rows[j-1]
			} else {
				break
			}
		}
	}
	if len(rows) > 80 {
		rows = rows[:80]
	}
	return rows, nil
}

// ---------------------------------------------------------------------------
// Fatti

// DoraFacts: i quattro numeri dell'applicazione sugli ultimi fact_days giorni.
func (s *Service) DoraFacts(ctx context.Context, tx pgx.Tx, appID string, f engine.Facts) error {
	st, err := loadDoraSettings(ctx, tx)
	if err != nil {
		return err
	}
	now := s.NowUTC()
	from := now.AddDate(0, 0, -st.FactDays)
	data, err := loadDora(ctx, tx, from.Add(-90*24*time.Hour), now.Add(time.Minute), appID)
	if err != nil {
		return err
	}
	data.analyze(st)
	v := calcValues(data.deploys, data.incidents, from, now.Add(time.Minute), now.Add(time.Minute))
	if v.Attempts == 0 && v.MTTRN == 0 {
		return nil
	}
	f.Set("release_frequency", v.Freq)
	if v.Lead != nil {
		f.Set("lead_time_days", *v.Lead)
	}
	if v.CFR != nil {
		f.Set("change_failure_rate", *v.CFR)
	}
	if v.MTTR != nil {
		f.Set("mttr_hours", *v.MTTR)
	}
	return nil
}

func (s *Service) RegisterDoraFacts(eng *engine.Service, appType string) {
	eng.DescribeFacts(appType,
		engine.FactInfo{Key: "release_frequency", Name: "Rilasci in produzione a settimana (ultimi giorni configurati)", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "lead_time_days", Name: "Lead time delle modifiche, mediana in giorni", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "change_failure_rate", Name: "Tasso di fallimento dei rilasci in produzione (%)", Kind: "number", Example: "12"},
		engine.FactInfo{Key: "mttr_hours", Name: "Tempo di ripristino degli incidenti, mediana in ore", Kind: "number", Example: "4"},
	)
}
