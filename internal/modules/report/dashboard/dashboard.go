package dashboard

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/modules/report/status"
	"regia/internal/platform/rbac"
)

// Dashboard di portafoglio Ogni numero ha la query del
// linguaggio di ricerca che riproduce lo stesso insieme: la lista filtrata è la prova
// del numero. Le aggregazioni girano in SQL; l'API tiene una cache breve per tenant.

// Filter: unità richiedente (nome), driver, periodo di creazione (AAAA-MM-GG, estremi inclusi).
type Filter struct {
	Unit   string `json:"unit"`
	Driver string `json:"driver"`
	From   string `json:"from"`
	To     string `json:"to"`
}

// Key identifica il filtro nella cache.
func (f Filter) Key() string { return f.Unit + "|" + f.Driver + "|" + f.From + "|" + f.To }

// Number è un conteggio del cruscotto con la query che elenca le richieste contate: il numero porta sempre
// alla lista da cui nasce.
type Number struct {
	Count int    `json:"count"`
	Query string `json:"query"`
}

// PhaseStat è una fase del processo nel cruscotto: quante richieste ci sono (con la query corrispondente) e il
// tempo medio di attraversamento. OffPath segna le fasi fuori dal percorso principale.
type PhaseStat struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	OffPath  bool   `json:"off_path"`
	Count    int    `json:"count"`
	Query    string `json:"query"`
	// AvgDays: tempo medio di attraversamento (permanenze concluse); Stays quante.
	AvgDays   *float64 `json:"avg_days"`
	Median    *float64 `json:"median"`
	P90       *float64 `json:"p90"`
	Reentries int      `json:"reentries"`
	Stays     int      `json:"stays"`
	// WaitDays: da quanto, in media, le richieste ora nella fase vi si trovano.
	WaitDays *float64 `json:"wait_days"`
}

// IndicatorStat è il conteggio di un indicatore normativo configurato (una query libera con etichetta); More
// vale true se il conteggio si è fermato al limite.
type IndicatorStat struct {
	Label string `json:"label"`
	Count int    `json:"count"`
	More  bool   `json:"more"` // il conteggio si è fermato al limite
	Query string `json:"query"`
}

// FinanceStat è il quadro del budget nel cruscotto, in centesimi: approvato, speso, impegnato e percentuale di
// consumo (nil se manca il budget). Si legge solo con finance.read.
type FinanceStat struct {
	Currency       string   `json:"currency"`
	ApprovedCents  int64    `json:"approved_cents"`
	ActualCents    int64    `json:"actual_cents"`
	CommittedCents int64    `json:"committed_cents"`
	ConsumptionPct *float64 `json:"consumption_pct"`
	BudgetQuery    string   `json:"budget_query"`
	CostQuery      string   `json:"cost_query"`
	WithBudget     int      `json:"with_budget"`
	WithCosts      int      `json:"with_costs"`
	// Dettaglio, solo con finance.read.
	CanSeeDetails bool             `json:"can_see_details"`
	ByRequest     []RequestFinance `json:"by_request,omitempty"`
	ByCategory    []CategoryCost   `json:"by_category,omitempty"`
}

// RequestFinance è il budget di una singola richiesta nel cruscotto, in centesimi: approvato, speso, impegnato
// e percentuale di consumo (nil se manca il budget).
type RequestFinance struct {
	Key            string   `json:"key"`
	Title          string   `json:"title"`
	ApprovedCents  int64    `json:"approved_cents"`
	ActualCents    int64    `json:"actual_cents"`
	CommittedCents int64    `json:"committed_cents"`
	ConsumptionPct *float64 `json:"consumption_pct"`
}

// CategoryCost è il costo di una categoria di spesa nel cruscotto, in centesimi: speso e impegnato, con la
// natura della categoria.
type CategoryCost struct {
	Category       string `json:"category"`
	Nature         string `json:"nature"`
	ActualCents    int64  `json:"actual_cents"`
	CommittedCents int64  `json:"committed_cents"`
}

// TeamCount è il numero di elementi di un team (qui le valutazioni in ritardo) con la query che li elenca.
type TeamCount struct {
	Team  string `json:"team"`
	Count int    `json:"count"`
	Query string `json:"query"`
}

// TeamLoadStat è il carico di un team nel periodo del cruscotto: capacità e carico in giorni, picco in
// percentuale, settimane in sovraccarico e andamento settimanale (carico su capacità, in percentuale).
type TeamLoadStat struct {
	Team         string    `json:"team"`
	CapacityDays float64   `json:"capacity_days"`
	LoadDays     float64   `json:"load_days"`
	PeakPct      float64   `json:"peak_pct"`
	OverWeeks    int       `json:"over_weeks"`
	Weeks        []float64 `json:"weeks"` // carico/capacità per settimana (%)
	Query        string    `json:"query"`
}

// Slice è una fetta di una distribuzione del cruscotto (per driver o per unità, oppure una voce del filtro):
// chiave, etichetta, numero di richieste e query.
type Slice struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
	Query string `json:"query"`
}

// RAGStat riassume i semafori degli ultimi status report: quanti verdi, gialli e rossi, quanti report attesi e
// non arrivati, e l'elenco dei più recenti con i rossi in testa.
type RAGStat struct {
	Green   Number    `json:"green"`
	Amber   Number    `json:"amber"`
	Red     Number    `json:"red"`
	Overdue Number    `json:"overdue"` // report attesi e non arrivati
	Items   []RAGItem `json:"items"`   // gli ultimi report, prima i rossi
}

// RAGItem è un status report nell'elenco dei semafori del cruscotto: semaforo generale e per dimensione
// (tempi, costi, perimetro, rischi) e fine del periodo; Overdue se ne è atteso uno più recente.
type RAGItem struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Overall   string `json:"overall"`
	Schedule  string `json:"schedule"`
	Cost      string `json:"cost"`
	Scope     string `json:"scope"`
	Risk      string `json:"risk"`
	PeriodEnd string `json:"period_end"`
	Overdue   bool   `json:"overdue"`
}

// Dashboard è il cruscotto di portafoglio calcolato da Portfolio: ogni numero porta la query delle richieste
// contate. Il perimetro dipende dai permessi di chi legge e il dettaglio finanziario si vede solo con
// finance.read.
type Dashboard struct {
	AsOf             string          `json:"as_of"`
	Filter           Filter          `json:"filter"`
	BaseQuery        string          `json:"base_query"`
	Total            Number          `json:"total"`
	Open             Number          `json:"open"`
	Phases           []PhaseStat     `json:"phases"`
	LateDesired      Number          `json:"late_desired"`
	LateDeadline     Number          `json:"late_deadline"`
	DeadlineSoon     Number          `json:"deadline_soon"` // scadenza normativa entro 90 giorni
	Mandatory        Number          `json:"mandatory"`
	Regulatory       []IndicatorStat `json:"regulatory"`
	Finance          FinanceStat     `json:"finance"`
	ReviewsLate      []TeamCount     `json:"reviews_late"`
	ReviewsLateTotal Number          `json:"reviews_late_total"`
	TeamLoad         []TeamLoadStat  `json:"team_load"`
	LoadFrom         string          `json:"load_from"`
	LoadTo           string          `json:"load_to"`
	ByDriver         []Slice         `json:"by_driver"`
	ByUnit           []Slice         `json:"by_unit"`
	RAG              RAGStat         `json:"rag"`
	Units            []Slice         `json:"units"` // unità per il filtro
}

// indicatorLimit: oltre, il conteggio di un indicatore normativo si ferma (è una query libera).
const indicatorLimit = 1000

// Portfolio calcola il cruscotto. Serve element.read, sull'organizzazione o su unità: chi legge solo
// alcune unità (il direttore della sua direzione) vede le richieste del suo perimetro. Il dettaglio
// finanziario solo con finance.read.
func (s *Service) Portfolio(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter) (*Dashboard, error) {
	if !actor.HasSomewhere(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	var scope []string // nil: tutta l'organizzazione
	if !actor.Has(rbac.ElementRead) {
		scope = actor.Units[rbac.ElementRead]
	}
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	d := &Dashboard{AsOf: core.Day(c.Today), Filter: f}
	// --- Filtri e query di base.
	pf, err := portfolioFilter(ctx, tx, c, f, s.reasons)
	if err != nil {
		return nil, err
	}
	base := pf.base
	d.Filter, d.BaseQuery = pf.f, base
	q := func(extra string) string { return base + " " + extra }

	args := []any{pf.unit, pf.driver, pf.from, pf.to}
	reqCTE, err := dashPerimeter(ctx, tx, args, scope)
	if err != nil {
		return nil, err
	}

	// --- Conteggi semplici.
	if err := portfolioCounts(ctx, tx, d, reqCTE, args, c.Today, base, q); err != nil {
		return nil, err
	}

	// --- Fasi: quante richieste per fase, permanenza media conclusa e attesa attuale.
	if err := s.phases(ctx, tx, d, reqCTE, args, q); err != nil {
		return nil, err
	}

	// --- Indicatori normativi: query libere del tenant, contate con il motore di ricerca
	// (così il numero è per costruzione quello della lista).
	if err := s.portfolioRegulatory(ctx, tx, actor, d, q); err != nil {
		return nil, err
	}

	// --- Budget e costi (aggregati).
	if err := s.finance(ctx, tx, actor, d, reqCTE, args, q); err != nil {
		return nil, err
	}

	// --- Distribuzione delle richieste aperte per driver e per unità.
	if err := portfolioSlices(ctx, tx, d, reqCTE, args, q, s.reasons); err != nil {
		return nil, err
	}

	// --- Semafori degli ultimi status report (richieste aperte nel perimetro).
	if err := s.rag(ctx, tx, d, reqCTE, args, q, c.Today); err != nil {
		return nil, err
	}

	// --- Valutazioni in ritardo per team valutatore (tutto il portafoglio).
	if err := portfolioReviewsLate(ctx, tx, d, reqCTE, append(append([]any{}, args...), c.Today, scope)); err != nil {
		return nil, err
	}

	// --- Carico dei team nelle prossime otto settimane (tutto il portafoglio).
	// È un dato dell'organizzazione: chi legge solo il suo perimetro non lo riceve.
	lf, lt := c.Today, c.Today.AddDate(0, 0, 7*8-1)
	d.LoadFrom, d.LoadTo = core.Day(lf), core.Day(lt)
	d.TeamLoad = []TeamLoadStat{}
	if scope != nil {
		return d, nil
	}
	if err := s.portfolioTeamLoad(ctx, tx, actor, d, lf, lt); err != nil {
		return nil, err
	}
	return d, nil
}

// portfolioFilterState raccoglie il filtro normalizzato e i parametri della query di base.
type portfolioFilterState struct {
	f            Filter
	base         string
	unit, driver *string
	from, to     *time.Time
}

// portfolioFilter valida unità, driver e periodo, nell'ordine in cui il cruscotto li ha sempre letti.
func portfolioFilter(ctx context.Context, tx pgx.Tx, c core.Clock, f Filter, reasons ReadReasons) (portfolioFilterState, error) {
	p := portfolioFilterState{f: f, base: "tipo: " + core.RequestType}
	if p.f.Unit = strings.TrimSpace(p.f.Unit); p.f.Unit != "" {
		name, err := reportsql.New(tx).UnitNameByRef(ctx, p.f.Unit)
		if errors.Is(err, pgx.ErrNoRows) {
			return p, engine.NotFound("unit", "", "unità «%s» inesistente", p.f.Unit)
		}
		if err != nil {
			return p, err
		}
		p.f.Unit, p.unit = name, &name
		p.base += " unita: " + core.Quote(name)
	}
	if p.f.Driver != "" {
		drivers, err := reasons(ctx, tx)
		if err != nil {
			return p, err
		}
		if !drivers.Has(p.f.Driver) {
			return p, engine.InvalidValue("driver", "motivazione inesistente")
		}
		p.driver = &p.f.Driver
		p.base += " driver: " + core.Quote(drivers.Word(p.f.Driver))
	}
	if p.f.From != "" || p.f.To != "" {
		if err := p.period(c); err != nil {
			return p, err
		}
	}
	return p, nil
}

// period legge gli estremi del periodo di creazione e li aggiunge alla query di base.
func (p *portfolioFilterState) period(c core.Clock) error {
	var a, b string
	if p.f.From != "" {
		t, err := core.ParseDay("from", p.f.From)
		if err != nil {
			return err
		}
		x := c.StartOf(t)
		p.from, a = &x, core.Day(t)
	}
	if p.f.To != "" {
		t, err := core.ParseDay("to", p.f.To)
		if err != nil {
			return err
		}
		x := c.StartOf(t.AddDate(0, 0, 1))
		p.to, b = &x, core.Day(t)
	}
	if p.from != nil && p.to != nil && !p.from.Before(*p.to) {
		return engine.InvalidCode("validation.report.period_ends_before_start", "from", "il periodo finisce prima di cominciare")
	}
	p.base += " creata: " + a + ".." + b
	return nil
}

// portfolioCounts riempie i numeri in cima al cruscotto con una sola lettura.
func portfolioCounts(ctx context.Context, tx pgx.Tx, d *Dashboard, reqCTE string, args []any, today time.Time, base string, q func(string) string) error {
	var total, open, lateDesired, lateDeadline, soon, mandatory int
	if err := tx.QueryRow(ctx, reqCTE+`
		select count(*), count(*) filter (where resolved_at is null),
		       count(*) filter (where resolved_at is null and desired_date < $5),
		       count(*) filter (where resolved_at is null and regulatory_deadline < $5),
		       count(*) filter (where resolved_at is null and regulatory_deadline >= $5 and regulatory_deadline <= $6),
		       count(*) filter (where resolved_at is null and mandatory)
		from req`, append(append([]any{}, args...), today, today.AddDate(0, 0, 90))...).Scan(&total, &open, &lateDesired, &lateDeadline, &soon, &mandatory); err != nil {
		return err
	}
	d.Total = Number{total, base}
	d.Open = Number{open, q("fase: aperta")}
	d.LateDesired = Number{lateDesired, q("fase: aperta desiderata: <oggi")}
	d.LateDeadline = Number{lateDeadline, q("fase: aperta scadenza: <oggi")}
	d.DeadlineSoon = Number{soon, q("fase: aperta scadenza: oggi..+90g")}
	d.Mandatory = Number{mandatory, q("fase: aperta obbligatoria: sì")}
	return nil
}

// portfolioRegulatory conta gli indicatori normativi saltando quelli con una query non più valida.
func (s *Service) portfolioRegulatory(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *Dashboard, q func(string) string) error {
	st, err := core.GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	d.Regulatory = []IndicatorStat{}
	for _, ind := range st.Regulatory {
		query := q("fase: aperta " + ind.Query)
		n, more, err := s.count(ctx, tx, actor, query, indicatorLimit)
		if err != nil {
			var qe *engine.QueryError
			if errors.As(err, &qe) {
				continue // indicatore non più valido (campo rinominato): si salta
			}
			return err
		}
		d.Regulatory = append(d.Regulatory, IndicatorStat{Label: ind.Label, Count: n, More: more, Query: query})
	}
	return nil
}

// portfolioSlices distribuisce le richieste aperte per driver e per unità e legge l'elenco delle unità per il filtro.
func portfolioSlices(ctx context.Context, tx pgx.Tx, d *Dashboard, reqCTE string, args []any, q func(string) string, reasons ReadReasons) error {
	drivers, err := reasons(ctx, tx)
	if err != nil {
		return err
	}
	d.ByDriver = []Slice{}
	rows, err := tx.Query(ctx, reqCTE+` select coalesce(driver, ''), count(*) from req where resolved_at is null group by 1 order by 2 desc, 1`, args...)
	if err != nil {
		return err
	}
	var key string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&key, &n}, func() error {
		sl := Slice{Key: key, Count: n}
		if key == "" {
			sl.Label, sl.Query = "Senza driver", q("fase: aperta driver: vuoto")
		} else {
			sl.Label, sl.Query = drivers.Label(key), q("fase: aperta driver: "+core.Quote(drivers.Word(key)))
		}
		d.ByDriver = append(d.ByDriver, sl)
		return nil
	}); err != nil {
		return err
	}
	d.ByUnit = []Slice{}
	rows, err = tx.Query(ctx, reqCTE+` select coalesce(u.name, ''), count(*) from req
		left join org_units u on u.tenant_id = app_tenant() and u.id = req.requesting_unit_id
		where req.resolved_at is null group by 1 order by 2 desc, 1`, args...)
	if err != nil {
		return err
	}
	if _, err := pgx.ForEachRow(rows, []any{&key, &n}, func() error {
		sl := Slice{Key: key, Label: key, Count: n, Query: q("fase: aperta unita: " + core.Quote(key))}
		if key == "" {
			sl.Label, sl.Query = "Senza unità", q("fase: aperta unita: vuoto")
		}
		d.ByUnit = append(d.ByUnit, sl)
		return nil
	}); err != nil {
		return err
	}
	d.Units = []Slice{}
	units, err := reportsql.New(tx).ActiveUnits(ctx)
	if err != nil {
		return err
	}
	for _, u := range units {
		d.Units = append(d.Units, Slice{Key: u.ID, Label: u.Name})
	}
	return nil
}

// portfolioReviewsLate conta le valutazioni oltre la scadenza per team valutatore; args porta già oggi e il perimetro.
func portfolioReviewsLate(ctx context.Context, tx pgx.Tx, d *Dashboard, reqCTE string, args []any) error {
	d.ReviewsLate = []TeamCount{}
	rows, err := tx.Query(ctx, reqCTE+` select rt.name, count(*) from ext_review x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
		join org_units rt on rt.tenant_id = x.tenant_id and rt.id = x.unit_id
		where x.stage in ('submitted', 'exam') and x.due_on < $5
		  and ($6::uuid[] is null or e.parent_id in (select id from req))
		group by rt.name order by 2 desc, 1`, args...)
	if err != nil {
		return err
	}
	var name string
	var n int
	lateTotal := 0
	if _, err := pgx.ForEachRow(rows, []any{&name, &n}, func() error {
		d.ReviewsLate = append(d.ReviewsLate, TeamCount{Team: name, Count: n,
			Query: "tipo: " + core.ReviewType + " valutatore: " + core.Quote(name) + " scadenza_sla: <oggi"})
		lateTotal += n
		return nil
	}); err != nil {
		return err
	}
	d.ReviewsLateTotal = Number{lateTotal, "tipo: " + core.ReviewType + " scadenza_sla: <oggi"}
	return nil
}

// portfolioTeamLoad calcola il carico settimanale dei team, in ordine di picco decrescente.
func (s *Service) portfolioTeamLoad(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *Dashboard, lf, lt time.Time) error {
	loads, err := s.Plan.Load(ctx, tx, actor, core.Day(lf), core.Day(lt))
	if err != nil {
		return err
	}
	for _, t := range loads {
		ts := TeamLoadStat{Team: t.Name, Weeks: []float64{}, Query: "tipo: " + core.ImpactType + " team: " + core.Quote(t.Name) + " fase: aperta"}
		for _, w := range t.Weeks {
			ts.CapacityDays += w.Capacity
			ts.LoadDays += w.Load
			pct := 0.0
			if w.Capacity > 0 {
				pct = math.Round(w.Load * 100 / w.Capacity)
			}
			ts.Weeks = append(ts.Weeks, pct)
			ts.PeakPct = math.Max(ts.PeakPct, pct)
			if w.Load > w.Capacity {
				ts.OverWeeks++
			}
		}
		ts.CapacityDays, ts.LoadDays = status.Round1(ts.CapacityDays), status.Round1(ts.LoadDays)
		d.TeamLoad = append(d.TeamLoad, ts)
	}
	sort.SliceStable(d.TeamLoad, func(i, j int) bool { return d.TeamLoad[i].PeakPct > d.TeamLoad[j].PeakPct })
	return nil
}

// count conta i risultati di una query con il motore di ricerca, fino a limit.
func (s *Service) count(ctx context.Context, tx pgx.Tx, actor engine.Actor, query string, limit int) (int, bool, error) {
	n, cursor := 0, ""
	for {
		page, err := s.Eng.Search(ctx, tx, actor, query, 200, cursor)
		if err != nil {
			return 0, false, err
		}
		n += len(page.Items)
		if page.Next == "" {
			return n, false, nil
		}
		if n >= limit {
			return n, true, nil
		}
		cursor = page.Next
	}
}

func (s *Service) rag(ctx context.Context, tx pgx.Tx, d *Dashboard, reqCTE string, args []any, q func(string) string, today time.Time) error {
	st, err := core.GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	var green, amber, red, overdue int
	if err := tx.QueryRow(ctx, reqCTE+`
		select count(*) filter (where sc.last_overall = 'green'), count(*) filter (where sc.last_overall = 'amber'),
		       count(*) filter (where sc.last_overall = 'red'),
		       count(*) filter (where sc.next_due < $5 and o.name = any($6))
		from req join status_report_schedules sc on sc.element_id = req.id
		left join options o on o.tenant_id = app_tenant() and o.id = req.state_id
		where req.resolved_at is null`, append(append([]any{}, args...), today, st.Phases)...).Scan(&green, &amber, &red, &overdue); err != nil {
		return err
	}
	d.RAG = RAGStat{
		Green: Number{green, q("fase: aperta semaforo: verde")}, Amber: Number{amber, q("fase: aperta semaforo: giallo")},
		Red: Number{red, q("fase: aperta semaforo: rosso")}, Items: []RAGItem{},
	}
	// «In ritardo» si limita alle fasi in cui il report è atteso: la query le elenca.
	phases := make([]string, 0, len(st.Phases))
	for _, p := range st.Phases {
		phases = append(phases, core.Quote(p))
	}
	if len(phases) > 0 {
		d.RAG.Overdue = Number{overdue, q("fase: " + strings.Join(phases, ", ") + " prossimo_report: <oggi")}
	}
	rows, err := tx.Query(ctx, reqCTE+`
		select req.ref, req.title, r.overall, coalesce(r.schedule, 'green'), coalesce(r.cost, 'green'),
		       coalesce(r.scope, 'green'), coalesce(r.risk, 'green'), r.period_end, coalesce(sc.next_due < $5 and o.name = any($6), false)
		from req join status_report_schedules sc on sc.element_id = req.id
		join status_reports r on r.tenant_id = sc.tenant_id and r.id = sc.last_report_id
		left join options o on o.tenant_id = app_tenant() and o.id = req.state_id
		where req.resolved_at is null
		order by case r.overall when 'red' then 0 when 'amber' then 1 else 2 end, r.period_end desc limit 30`,
		append(append([]any{}, args...), today, st.Phases)...)
	if err != nil {
		return err
	}
	var it RAGItem
	var pe time.Time
	_, err = pgx.ForEachRow(rows, []any{&it.Key, &it.Title, &it.Overall, &it.Schedule, &it.Cost, &it.Scope, &it.Risk, &pe, &it.Overdue}, func() error {
		x := it
		x.PeriodEnd = core.Day(pe)
		d.RAG.Items = append(d.RAG.Items, x)
		return nil
	})
	return err
}
