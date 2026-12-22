package report

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/rbac"
)

import (
	"encoding/json"
	"regia/internal/modules/finance"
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

type Number struct {
	Count int    `json:"count"`
	Query string `json:"query"`
}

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

type IndicatorStat struct {
	Label string `json:"label"`
	Count int    `json:"count"`
	More  bool   `json:"more"` // il conteggio si è fermato al limite
	Query string `json:"query"`
}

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

type RequestFinance struct {
	Key            string   `json:"key"`
	Title          string   `json:"title"`
	ApprovedCents  int64    `json:"approved_cents"`
	ActualCents    int64    `json:"actual_cents"`
	CommittedCents int64    `json:"committed_cents"`
	ConsumptionPct *float64 `json:"consumption_pct"`
}

type CategoryCost struct {
	Category       string `json:"category"`
	Nature         string `json:"nature"`
	ActualCents    int64  `json:"actual_cents"`
	CommittedCents int64  `json:"committed_cents"`
}

type TeamCount struct {
	Team  string `json:"team"`
	Count int    `json:"count"`
	Query string `json:"query"`
}

type TeamLoadStat struct {
	Team         string    `json:"team"`
	CapacityDays float64   `json:"capacity_days"`
	LoadDays     float64   `json:"load_days"`
	PeakPct      float64   `json:"peak_pct"`
	OverWeeks    int       `json:"over_weeks"`
	Weeks        []float64 `json:"weeks"` // carico/capacità per settimana (%)
	Query        string    `json:"query"`
}

type Slice struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
	Query string `json:"query"`
}

type RAGStat struct {
	Green   Number    `json:"green"`
	Amber   Number    `json:"amber"`
	Red     Number    `json:"red"`
	Overdue Number    `json:"overdue"` // report attesi e non arrivati
	Items   []RAGItem `json:"items"`   // gli ultimi report, prima i rossi
}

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
	c, err := s.clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	d := &Dashboard{AsOf: day(c.today), Filter: f}
	// --- Filtri e query di base.
	pf, err := portfolioFilter(ctx, tx, c, f)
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
	if err := portfolioCounts(ctx, tx, d, reqCTE, args, c.today, base, q); err != nil {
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
	if err := portfolioSlices(ctx, tx, d, reqCTE, args, q); err != nil {
		return nil, err
	}

	// --- Semafori degli ultimi status report (richieste aperte nel perimetro).
	if err := s.rag(ctx, tx, d, reqCTE, args, q, c.today); err != nil {
		return nil, err
	}

	// --- Valutazioni in ritardo per team valutatore (tutto il portafoglio).
	if err := portfolioReviewsLate(ctx, tx, d, reqCTE, append(append([]any{}, args...), c.today, scope)); err != nil {
		return nil, err
	}

	// --- Carico dei team nelle prossime otto settimane (tutto il portafoglio).
	// È un dato dell'organizzazione: chi legge solo il suo perimetro non lo riceve.
	lf, lt := c.today, c.today.AddDate(0, 0, 7*8-1)
	d.LoadFrom, d.LoadTo = day(lf), day(lt)
	d.TeamLoad = []TeamLoadStat{}
	if scope != nil {
		return d, nil
	}
	if err := s.portfolioTeamLoad(ctx, tx, actor, d, lf, lt); err != nil {
		return nil, err
	}
	return d, nil
}

// count conta i risultati di una query con il motore di ricerca, fino a limit.
func (s *Service) count(ctx context.Context, tx pgx.Tx, actor engine.Actor, query string, limit int) (int, bool, error) {
	n, cursor := 0, ""
	for {
		page, err := s.eng.Search(ctx, tx, actor, query, 200, cursor)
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

func (s *Service) phases(ctx context.Context, tx pgx.Tx, d *Dashboard, reqCTE string, args []any, q func(string) string) error {
	t, err := engine.LoadType(ctx, tx, requestType)
	if err != nil {
		return err
	}
	by := map[string]*phaseAcc{}
	get := func(name string) *phaseAcc {
		if by[name] == nil {
			by[name] = &phaseAcc{}
		}
		return by[name]
	}
	if err := phaseCounts(ctx, tx, reqCTE, args, get); err != nil {
		return err
	}
	if err := phaseStays(ctx, tx, reqCTE, args, get); err != nil {
		return err
	}
	d.Phases = []PhaseStat{}
	for _, st := range t.States {
		a := get(st.Name)
		d.Phases = append(d.Phases, PhaseStat{Name: st.Name, Category: st.Category, OffPath: st.OffPath, Count: a.count,
			Query: q("fase: " + quote(st.Name)), AvgDays: a.avg, Stays: a.stays, WaitDays: a.wait, Median: a.median, P90: a.p90, Reentries: a.reentries})
	}
	return nil
}

func (s *Service) finance(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *Dashboard, reqCTE string, args []any, q func(string) string) error {
	st, err := finance.GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	fs := FinanceStat{Currency: st.BaseCurrency, BudgetQuery: q("budget_approvato: presente"), CostQuery: q("con_costi: presente"), CanSeeDetails: finance.CanRead(actor)}
	// Per ogni richiesta: budget approvato (versioni correnti con i trasferimenti approvati),
	// consuntivo e impegnato degli aggregati della richiesta, dei suoi impatti e dei figli.
	if err := tx.QueryRow(ctx, reqCTE+financePerRequest+`
		select coalesce(sum(approved), 0)::bigint, coalesce(sum(actual), 0)::bigint, coalesce(sum(committed), 0)::bigint,
		       count(*) filter (where approved is not null),
		       count(*) filter (where id in (select rid from fam join cost_rollups r on r.element_id = fam.eid))
		from per`, args...).Scan(&fs.ApprovedCents, &fs.ActualCents, &fs.CommittedCents, &fs.WithBudget, &fs.WithCosts); err != nil {
		return err
	}
	if fs.ApprovedCents > 0 {
		v := round1(float64(fs.ActualCents) * 100 / float64(fs.ApprovedCents))
		fs.ConsumptionPct = &v
	}
	if fs.CanSeeDetails {
		if err := financeDetails(ctx, tx, reqCTE, args, &fs); err != nil {
			return err
		}
	}
	d.Finance = fs
	return nil
}

func (s *Service) rag(ctx context.Context, tx pgx.Tx, d *Dashboard, reqCTE string, args []any, q func(string) string, today time.Time) error {
	st, err := GetSettings(ctx, tx)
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
		phases = append(phases, quote(p))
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
		x.PeriodEnd = day(pe)
		d.RAG.Items = append(d.RAG.Items, x)
		return nil
	})
	return err
}

// ---------------------------------------------------------------------------
// Pannelli scelti da ciascuno (tabella dashboards, una riga per persona).

// Panels sono i pannelli del cruscotto, nell'ordine di default.
var Panels = []struct{ Key, Label string }{
	{"phases", "Richieste per fase e tempi di attraversamento"},
	{"late", "Richieste in ritardo"},
	{"regulatory", "Obblighi normativi"},
	{"budget", "Budget e costi"},
	{"rag", "Semafori degli status report"},
	{"reviews", "Valutazioni in ritardo per team"},
	{"load", "Carico dei team"},
	{"driver", "Distribuzione per driver"},
	{"units", "Distribuzione per unità"},
}

type PanelPref struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Visible bool   `json:"visible"`
}

const layoutName = "portfolio"

// Layout restituisce i pannelli della persona: quelli salvati, poi i nuovi in coda.
func (s *Service) Layout(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]PanelPref, error) {
	if !actor.HasSomewhere(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	raw, err := reportsql.New(tx).GetDashboardLayout(ctx, reportsql.GetDashboardLayoutParams{OwnerID: actor.MemberID, Name: layoutName})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var saved []PanelPref
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &saved)
	}
	labels := map[string]string{}
	for _, p := range Panels {
		labels[p.Key] = p.Label
	}
	out := []PanelPref{}
	seen := map[string]bool{}
	for _, p := range saved {
		if l, ok := labels[p.Key]; ok && !seen[p.Key] {
			out = append(out, PanelPref{Key: p.Key, Label: l, Visible: p.Visible})
			seen[p.Key] = true
		}
	}
	for _, p := range Panels {
		if !seen[p.Key] {
			out = append(out, PanelPref{Key: p.Key, Label: p.Label, Visible: true})
		}
	}
	return out, nil
}

// SaveLayout salva scelta e ordine dei pannelli della persona.
func (s *Service) SaveLayout(ctx context.Context, tx pgx.Tx, actor engine.Actor, in []PanelPref) ([]PanelPref, error) {
	if !actor.HasSomewhere(rbac.ElementRead) || actor.MemberID == "" {
		return nil, engine.ErrForbidden
	}
	known := map[string]bool{}
	for _, p := range Panels {
		known[p.Key] = true
	}
	clean := []panelChoice{}
	seen := map[string]bool{}
	for _, p := range in {
		if !known[p.Key] {
			return nil, engine.NotFound("panels", "", "pannello «%s» inesistente", p.Key)
		}
		if seen[p.Key] {
			continue
		}
		seen[p.Key] = true
		clean = append(clean, panelChoice{Key: p.Key, Visible: p.Visible})
	}
	raw, _ := json.Marshal(clean)
	if err := reportsql.New(tx).SaveDashboardLayout(ctx, reportsql.SaveDashboardLayoutParams{Name: layoutName, OwnerID: actor.MemberID, Layout: raw}); err != nil {
		return nil, err
	}
	return s.Layout(ctx, tx, actor)
}

// dashSelect: le richieste del perimetro del cruscotto, con i filtri in $1-$4 (unità richiedente, motivazione,
// creazione da, a) e il perimetro di chi legge solo alcune unità in app.dash_scope (vuoto = tutto).
const dashSelect = `select e.id, e.number, e.title, e.state_id, e.created_at, e.resolved_at, e.ref,
		       d.driver, d.requesting_unit_id, d.desired_date, d.regulatory_deadline, coalesce(d.is_mandatory, false) as mandatory
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
		cross join (select string_to_array(nullif(current_setting('app.dash_scope', true), ''), ',')::uuid[] as units) sc
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
		  and ($1::text is null or d.requesting_unit_id in (select u.id from org_units u where lower(u.name) = lower($1)))
		  and ($2::text is null or d.driver = $2)
		  and ($3::timestamptz is null or e.created_at >= $3)
		  and ($4::timestamptz is null or e.created_at < $4)
		  and (sc.units is null or e.unit_id = any(sc.units) or d.requesting_unit_id = any(sc.units))`

// dashPerimeter prepara il perimetro delle richieste e restituisce la CTE «req» da cui leggono le query del
// cruscotto, che ricevono sempre i filtri come $1-$4. Di norma il perimetro si calcola una volta in una
// tabella temporanea della transazione, invece di ripetere il join su tutte le richieste in ~15 query (con
// 120.000 richieste: da 1,2 s a meno di 0,4 s, benchmark 2026-11-24). In una transazione di sola lettura
// (chi amministra vede l'organizzazione come un'altra persona) una tabella non si può creare: il perimetro
// diventa una CTE materializzata, calcolata in ogni query.
//
// Per questo le query del cruscotto che leggono «req» restano SQL testuale e non passano da sqlc: il prefisso
// cambia a runtime (tabella temporanea o CTE) e la tabella temporanea non esiste quando le query si verificano.
func dashPerimeter(ctx context.Context, tx pgx.Tx, args []any, scope []string) (string, error) {
	if scope != nil && len(scope) == 0 {
		return "", engine.ErrForbidden // un perimetro vuoto non vuol dire «tutto»
	}
	var readOnly bool
	if err := tx.QueryRow(ctx, `select set_config('app.dash_scope', $1, true) is not null, current_setting('transaction_read_only') = 'on'`,
		strings.Join(scope, ",")).Scan(new(bool), &readOnly); err != nil {
		return "", err
	}
	if readOnly {
		return `with req as materialized (` + dashSelect + `)`, nil
	}
	if _, err := tx.Exec(ctx, `create temp table dash_req (
			id uuid, number bigint, title text, state_id uuid, created_at timestamptz, resolved_at timestamptz,
			ref text, driver text, requesting_unit_id uuid, desired_date date, regulatory_deadline date, mandatory boolean
		) on commit drop`); err != nil {
		return "", err
	}
	// La tabella si riempie con i filtri veri; le query la rileggono con $1-$4 nel testo (sempre veri),
	// perché ogni query li riceve in blocco.
	if _, err := tx.Exec(ctx, `insert into dash_req `+dashSelect, args...); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `create index on dash_req (id)`); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `analyze dash_req`); err != nil {
		return "", err
	}
	return `with req as not materialized (select * from dash_req
		where ($1::text is null or true) and ($2::text is null or true) and ($3::timestamptz is null or true) and ($4::timestamptz is null or true))`, nil
}

// portfolioFilterState raccoglie il filtro normalizzato e i parametri della query di base.
type portfolioFilterState struct {
	f            Filter
	base         string
	unit, driver *string
	from, to     *time.Time
}

// portfolioFilter valida unità, driver e periodo, nell'ordine in cui il cruscotto li ha sempre letti.
func portfolioFilter(ctx context.Context, tx pgx.Tx, c clock, f Filter) (portfolioFilterState, error) {
	p := portfolioFilterState{f: f, base: "tipo: " + requestType}
	if p.f.Unit = strings.TrimSpace(p.f.Unit); p.f.Unit != "" {
		name, err := reportsql.New(tx).UnitNameByRef(ctx, p.f.Unit)
		if errors.Is(err, pgx.ErrNoRows) {
			return p, engine.NotFound("unit", "", "unità «%s» inesistente", p.f.Unit)
		}
		if err != nil {
			return p, err
		}
		p.f.Unit, p.unit = name, &name
		p.base += " unita: " + quote(name)
	}
	if p.f.Driver != "" {
		w, ok := driverWord[p.f.Driver]
		if !ok {
			return p, engine.InvalidValue("driver", "driver non valido (strategic, regulatory, operational, efficiency, risk)")
		}
		p.driver = &p.f.Driver
		p.base += " driver: " + w
	}
	if p.f.From != "" || p.f.To != "" {
		if err := p.period(c); err != nil {
			return p, err
		}
	}
	return p, nil
}

// period legge gli estremi del periodo di creazione e li aggiunge alla query di base.
func (p *portfolioFilterState) period(c clock) error {
	var a, b string
	if p.f.From != "" {
		t, err := parseDay("from", p.f.From)
		if err != nil {
			return err
		}
		x := c.startOf(t)
		p.from, a = &x, day(t)
	}
	if p.f.To != "" {
		t, err := parseDay("to", p.f.To)
		if err != nil {
			return err
		}
		x := c.startOf(t.AddDate(0, 0, 1))
		p.to, b = &x, day(t)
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
	st, err := GetSettings(ctx, tx)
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
func portfolioSlices(ctx context.Context, tx pgx.Tx, d *Dashboard, reqCTE string, args []any, q func(string) string) error {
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
			sl.Label, sl.Query = driverLabel[key], q("fase: aperta driver: "+driverWord[key])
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
		sl := Slice{Key: key, Label: key, Count: n, Query: q("fase: aperta unita: " + quote(key))}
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
			Query: "tipo: " + reviewType + " valutatore: " + quote(name) + " scadenza_sla: <oggi"})
		lateTotal += n
		return nil
	}); err != nil {
		return err
	}
	d.ReviewsLateTotal = Number{lateTotal, "tipo: " + reviewType + " scadenza_sla: <oggi"}
	return nil
}

// portfolioTeamLoad calcola il carico settimanale dei team, in ordine di picco decrescente.
func (s *Service) portfolioTeamLoad(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *Dashboard, lf, lt time.Time) error {
	loads, err := s.plan.Load(ctx, tx, actor, day(lf), day(lt))
	if err != nil {
		return err
	}
	for _, t := range loads {
		ts := TeamLoadStat{Team: t.Name, Weeks: []float64{}, Query: "tipo: " + impactType + " team: " + quote(t.Name) + " fase: aperta"}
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
		ts.CapacityDays, ts.LoadDays = round1(ts.CapacityDays), round1(ts.LoadDays)
		d.TeamLoad = append(d.TeamLoad, ts)
	}
	sort.SliceStable(d.TeamLoad, func(i, j int) bool { return d.TeamLoad[i].PeakPct > d.TeamLoad[j].PeakPct })
	return nil
}

// phaseAcc accumula, per fase, i numeri letti da due query diverse.
type phaseAcc struct {
	count, stays           int
	avg, wait, median, p90 *float64
	reentries              int
}

// phaseCounts conta le richieste per fase e da quanto si trovano lì (ultimo cambio di fase o creazione).
func phaseCounts(ctx context.Context, tx pgx.Tx, reqCTE string, args []any, get func(string) *phaseAcc) error {
	// Quante per fase e da quanto si trovano lì (ultimo cambio di fase o creazione).
	rows, err := tx.Query(ctx, reqCTE+`
		select o.name, count(*),
		       avg(extract(epoch from (now() - coalesce(
		           (select max(a.created_at) from activities a where a.element_id = req.id and a.kind = 'state'), req.created_at))) / 86400)
		         filter (where req.resolved_at is null)
		from req join options o on o.tenant_id = app_tenant() and o.id = req.state_id
		group by o.name`, args...)
	if err != nil {
		return err
	}
	var name string
	var n int
	var wait *float64
	if _, err := pgx.ForEachRow(rows, []any{&name, &n, &wait}, func() error {
		a := get(name)
		a.count = n
		if wait != nil {
			v := round1(*wait)
			a.wait = &v
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// phaseStays calcola le permanenze concluse: media, mediana, 90° percentile e rientri.
func phaseStays(ctx context.Context, tx pgx.Tx, reqCTE string, args []any, get func(string) *phaseAcc) error {
	// Permanenze concluse: ogni cambio di fase chiude la permanenza nella fase di partenza,
	// iniziata con il cambio precedente (o con la creazione).
	rows, err := tx.Query(ctx, reqCTE+`,
		mv as (
			select a.element_id, a.created_at as at, a.removed->>'name' as phase,
			       lag(a.created_at) over (partition by a.element_id order by a.created_at, a.id) as prev
			from activities a join req on req.id = a.element_id
			where a.kind = 'state'
		)
		select mv.phase, count(*), avg(extract(epoch from (mv.at - coalesce(mv.prev, req.created_at))) / 86400),
 percentile_cont(0.5) within group(order by extract(epoch from (mv.at-coalesce(mv.prev,req.created_at)))/86400),
 percentile_cont(0.9) within group(order by extract(epoch from (mv.at-coalesce(mv.prev,req.created_at)))/86400),
 count(*)-count(distinct mv.element_id)
		from mv join req on req.id = mv.element_id
		where mv.phase is not null
		group by mv.phase`, args...)
	if err != nil {
		return err
	}
	var name string
	var n int
	var avg, md, slow *float64
	var reentries int
	if _, err := pgx.ForEachRow(rows, []any{&name, &n, &avg, &md, &slow, &reentries}, func() error {
		a := get(name)
		a.stays = n
		a.reentries = reentries
		if md != nil && slow != nil {
			mid, high := round1(*md), round1(*slow)
			a.median = &mid
			a.p90 = &high
		}
		if avg != nil {
			v := round1(*avg)
			a.avg = &v
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// financePerRequest: per ogni richiesta, budget approvato (versioni correnti con i trasferimenti approvati),
// consuntivo e impegnato degli aggregati della richiesta, dei suoi impatti e dei figli.
const financePerRequest = `,
	fam as (
		select id as rid, id as eid from req
		union select x.request_id, x.element_id from ext_impact x join req on req.id = x.request_id
		union select e.parent_id, e.id from elements e join req on req.id = e.parent_id where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	),
	cost as (
		select fam.rid, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint as actual,
		       coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint as committed
		from cost_rollups r join fam on fam.eid = r.element_id group by fam.rid
	),
	bl as (
		select b.element_id as rid, l.id as line_id, l.amount_cents
		from budgets b join req on req.id = b.element_id
		join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
		where b.status = 'approved' and b.kind <> 'forecast'
	),
	bud as (
		select bl.rid, sum(bl.amount_cents
			+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = bl.line_id and t.status = 'approved'), 0)
			- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = bl.line_id and t.status = 'approved'), 0))::bigint as approved
		from bl group by bl.rid
	),
	per as (
		select req.id, req.ref as key, req.title,
		       bud.approved, coalesce(cost.actual, 0) as actual, coalesce(cost.committed, 0) as committed
		from req left join bud on bud.rid = req.id left join cost on cost.rid = req.id
	)`

// financeDetails aggiunge al cruscotto le prime quindici richieste per costo e il riparto per categoria,
// visibili solo a chi può leggere la finanza.
func financeDetails(ctx context.Context, tx pgx.Tx, reqCTE string, args []any, fs *FinanceStat) error {
	rows, err := tx.Query(ctx, reqCTE+financePerRequest+`
		select key, title, coalesce(approved, 0), actual, committed from per
		where approved is not null or actual <> 0 or committed <> 0
		order by actual desc, coalesce(approved, 0) desc, key limit 15`, args...)
	if err != nil {
		return err
	}
	fs.ByRequest, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (RequestFinance, error) {
		var x RequestFinance
		err := r.Scan(&x.Key, &x.Title, &x.ApprovedCents, &x.ActualCents, &x.CommittedCents)
		if x.ApprovedCents > 0 {
			v := round1(float64(x.ActualCents) * 100 / float64(x.ApprovedCents))
			x.ConsumptionPct = &v
		}
		return x, err
	})
	if err != nil {
		return err
	}
	rows, err = tx.Query(ctx, reqCTE+`,
		fam as (
			select id as rid, id as eid from req
			union select x.request_id, x.element_id from ext_impact x join req on req.id = x.request_id
			union select e.parent_id, e.id from elements e join req on req.id = e.parent_id where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		)
		select c.name, c.nature, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint,
		       coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint
		from cost_rollups r join (select distinct eid from fam) f on f.eid = r.element_id
		join cost_categories c on c.tenant_id = r.tenant_id and c.id = r.cost_category_id
		group by c.name, c.nature order by 3 desc, 1`, args...)
	if err != nil {
		return err
	}
	fs.ByCategory, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CategoryCost])
	if err != nil {
		return err
	}
	if fs.ByRequest == nil {
		fs.ByRequest = []RequestFinance{}
	}
	if fs.ByCategory == nil {
		fs.ByCategory = []CategoryCost{}
	}
	return nil
}
