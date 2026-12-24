package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/metricssql"
	"regia/internal/modules/devsecops/pipeline"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

func (s *Service) tenantID(ctx context.Context, tx pgx.Tx) (string, error) {
	return metricssql.New(tx).TenantID(ctx)
}

// RecomputeDora ricalcola e salva i punti dei periodi (tutta la finestra se full, altrimenti il
// periodo in corso e il precedente). Sostituisce i punti dora.* della finestra.
func (s *Service) RecomputeDora(ctx context.Context, tx pgx.Tx, full bool) (pipeline.RecomputeReport, error) {
	now := s.NowUTC()
	rep := pipeline.RecomputeReport{At: now}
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
func (s *Service) Recompute(ctx context.Context, tx pgx.Tx, actor engine.Actor) (pipeline.RecomputeReport, error) {
	if !core.CanConfigure(actor) {
		return pipeline.RecomputeReport{}, engine.ErrForbidden
	}
	rep, err := s.RecomputeDora(ctx, tx, true)
	if err != nil {
		return rep, err
	}
	return rep, core.AuditEvent(ctx, tx, actor, "devsecops.dora_recompute", "metric_points", "", map[string]any{"points": rep.Points, "deploys": rep.Deploys, "incidents": rep.Incidnt})
}

// RecomputeTenant è il ricalcolo del job per un tenant già in transazione.
func (s *Service) RecomputeTenant(ctx context.Context, tx pgx.Tx, full bool) (pipeline.RecomputeReport, error) {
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
	if !actor.Has(core.PermRead) {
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
	if !core.CanConfigure(actor) {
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
	a := previewValues(data, tenant, cur, start, end, now)
	b := previewValues(data, tenant, proposed, start, end, now)
	rows := []PreviewRow{}
	for sub, va := range a {
		vb := b[sub]
		if va.Attempts == 0 && va.MTTRN == 0 && vb.Attempts == 0 && vb.MTTRN == 0 {
			continue
		}
		r := previewRowOf(sub, va, vb, cur, proposed)
		name, err := subjectName(ctx, tx, sub.Scope, sub.ID)
		if skip, ferr := skipPreviewSubject(err); ferr != nil {
			return nil, ferr
		} else if skip {
			continue
		}
		r.Name = name
		rows = append(rows, r)
	}
	sortPreviewRows(rows)
	if len(rows) > 80 {
		rows = rows[:80]
	}
	return rows, nil
}

// skipPreviewSubject distingue il soggetto che non esiste più o che chi legge non può vedere
// (la riga non si mostra) da un errore di lettura vero, che deve risalire.
func skipPreviewSubject(err error) (skip bool, fail error) {
	if err == nil {
		return false, nil
	}
	if errors.Is(err, engine.ErrNotFound) {
		return true, nil
	}
	return false, err
}

// previewValues analizza i dati con le impostazioni date e calcola i valori di ogni soggetto
// che non sia un servizio o un asset.
func previewValues(data *doraData, tenant string, st DoraSettings, start, end, now time.Time) map[Subject]Values {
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

// previewRowOf confronta i valori e i livelli di un soggetto con le impostazioni attuali e proposte.
func previewRowOf(sub Subject, va, vb Values, cur, proposed DoraSettings) PreviewRow {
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
	return r
}

func sortPreviewRows(rows []PreviewRow) {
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
}

// ---------------------------------------------------------------------------
// Fatti

// DoraFacts: i quattro numeri dell'applicazione sugli ultimi fact_days giorni.
func (s *Service) DoraFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	st, err := loadDoraSettings(ctx, tx)
	if err != nil {
		return err
	}
	now := s.NowUTC()
	from := now.AddDate(0, 0, -st.FactDays)
	data, err := loadAppDora(ctx, tx, from.Add(-90*24*time.Hour), now.Add(time.Minute), el.ID)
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

// RegisterDoraFacts dà al motore regole i quattro fatti DORA (frequenza dei rilasci, lead time,
// tasso di fallimento e tempo di ripristino) per il tipo di elemento indicato, così le condizioni li
// vedono nell'editor.
func (s *Service) RegisterDoraFacts(eng *engine.Service, appType string) {
	eng.Facts(appType, s.DoraFacts, "release_frequency", "lead_time_days", "change_failure_rate", "mttr_hours")
	eng.DescribeFacts(appType,
		engine.FactInfo{Key: "release_frequency", Name: "Rilasci in produzione a settimana (ultimi giorni configurati)", Kind: "number", Example: "2"},
		engine.FactInfo{Key: "lead_time_days", Name: "Lead time delle modifiche, mediana in giorni", Kind: "number", Example: "3"},
		engine.FactInfo{Key: "change_failure_rate", Name: "Tasso di fallimento dei rilasci in produzione (%)", Kind: "number", Example: "12"},
		engine.FactInfo{Key: "mttr_hours", Name: "Tempo di ripristino degli incidenti, mediana in ore", Kind: "number", Example: "4"},
	)
}
