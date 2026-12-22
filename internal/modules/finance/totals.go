package finance

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
)

// Totals sono i numeri di "Budget e costi" di una richiesta: li vede chiunque veda la
// richiesta, perché sono aggregati (budget per categoria, cost_rollups per mese e
// categoria), mai voci singole, persone o tariffe.
type Totals struct {
	Currency string `json:"currency"`
	// Preventivo: le stime della domanda (nella loro valuta).
	EstimateLowCents  *int64 `json:"estimate_low_cents"`
	EstimateHighCents *int64 `json:"estimate_high_cents"`
	EstimateCurrency  string `json:"estimate_currency"`
	// Budget approvato (versioni correnti, con i trasferimenti), in lavorazione, consuntivo, impegnato.
	ApprovedCents  *int64 `json:"approved_cents"`
	PendingCents   *int64 `json:"pending_cents"` // versione inviata o in bozza
	ActualCents    int64  `json:"actual_cents"`
	CommittedCents int64  `json:"committed_cents"`
	CapexCents     int64  `json:"capex_actual_cents"`
	// Previsione a finire: la previsione pubblicata, altrimenti l'EAC dell'earned value.
	ForecastCents  *int64  `json:"forecast_cents"`
	ForecastSource *string `json:"forecast_source"` // forecast | eac
	// Consumo: consuntivo / budget approvato (in %); soglie di allerta del tenant.
	ConsumptionPct *float64 `json:"consumption_pct"`
	// Esposizione: (consuntivo + impegnato) / budget approvato (in %); OverrunCents è quanto insieme lo superano.
	ExposurePct     *float64     `json:"exposure_pct"`
	OverrunCents    *int64       `json:"overrun_cents"`
	AlertThresholds []int        `json:"alert_thresholds"`
	ByCategory      []CatTotal   `json:"by_category"`
	ByMonth         []MonthTotal `json:"by_month"`
	Budgets         []BudgetRef  `json:"budgets"`
	EVEnabled       bool         `json:"ev_enabled"`
	// CanSeeDetails: l'attore ha finance.read (voci, tariffe, pagina /finance).
	CanSeeDetails bool `json:"can_see_details"`
	CanEdit       bool `json:"can_edit"`
}

// CatTotal è il budget, il consuntivo e l'impegnato di una categoria di costo, in centesimi.
type CatTotal struct {
	CategoryID     string `json:"cost_category_id"`
	Category       string `json:"category"`
	Nature         string `json:"nature"`
	BudgetCents    int64  `json:"budget_cents"`
	ActualCents    int64  `json:"actual_cents"`
	CommittedCents int64  `json:"committed_cents"`
}

// MonthTotal è il consuntivo e l'impegnato di un mese (AAAA-MM), in centesimi.
type MonthTotal struct {
	Month          string `json:"month"` // AAAA-MM
	ActualCents    int64  `json:"actual_cents"`
	CommittedCents int64  `json:"committed_cents"`
}

// BudgetRef è la versione corrente di un esercizio (senza righe). ElementKey è l'elemento a cui
// appartiene: nei totali del progetto i budget vengono dal progetto e dalle sue richieste.
type BudgetRef struct {
	ID         string `json:"id"`
	ElementKey string `json:"element_key"`
	// Restricted: il budget è di una richiesta riservata che chi guarda non vede.
	Restricted bool   `json:"restricted,omitempty"`
	FiscalYear string `json:"fiscal_year"`
	Kind       string `json:"kind"`
	Version    int    `json:"version"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
}

// RequestTotals dà i totali di una richiesta o di un progetto (stima del demand, budget approvato e in lavorazione, consuntivo, impegnato, previsione).
// Sono sempre aggregati: mai voci singole, persone o tariffe.
func (s *Service) RequestTotals(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Totals, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	t, err := s.totalsOf(ctx, tx, actor, st, []string{el.ID})
	if err != nil {
		return nil, err
	}
	est, err := allocsql.New(tx).DemandEstimate(ctx, el.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		t.EstimateLowCents, t.EstimateHighCents, t.EstimateCurrency = est.EstimateLowCents, est.EstimateHighCents, est.Currency
	}
	if t.EstimateCurrency == "" {
		t.EstimateCurrency = st.BaseCurrency
	}
	return t, nil
}

// ProjectTotals sono i totali del progetto (docs/development/projects.md): i budget del progetto e quelli
// delle richieste confluite, con consuntivo e impegnato di tutta la loro discendenza (work package,
// attività, epic, impatti), contati una volta sola. Non controlla chi guarda: lo fa il modulo dei
// progetti, che decide chi vede il budget del progetto.
func (s *Service) ProjectTotals(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, requestIDs []string) (*Totals, error) {
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	t, err := s.totalsOf(ctx, tx, actor, st, append([]string{projectID}, requestIDs...))
	if err != nil {
		return nil, err
	}
	t.EstimateCurrency = st.BaseCurrency
	return t, nil
}

// sumBudgetKinds somma i budget per genere: approvati, in approvazione e previsione pubblicata.
func (t *Totals) sumBudgetKinds() {
	var approved, pending, forecast int64
	var hasApproved, hasPending, hasForecast bool
	for _, b := range t.Budgets {
		switch {
		case b.Kind == "forecast" && b.Status == "approved":
			forecast, hasForecast = forecast+b.TotalCents, true
		case b.Kind == "forecast":
		case b.Status == "approved":
			approved, hasApproved = approved+b.TotalCents, true
		default:
			pending, hasPending = pending+b.TotalCents, true
		}
	}
	if hasApproved {
		t.ApprovedCents = &approved
	}
	if hasPending {
		t.PendingCents = &pending
	}
	if hasForecast {
		src := "forecast"
		t.ForecastCents, t.ForecastSource = &forecast, &src
	}
}

// setConsumption calcola consumo, esposizione e sforamento rispetto al budget approvato (se c'è e non è zero).
func (t *Totals) setConsumption() {
	if t.ApprovedCents != nil && *t.ApprovedCents > 0 {
		v := float64(t.ActualCents) * 100 / float64(*t.ApprovedCents)
		t.ConsumptionPct = &v
		exposure := t.ActualCents + t.CommittedCents
		x := float64(exposure) * 100 / float64(*t.ApprovedCents)
		t.ExposurePct = &x
		if exposure > *t.ApprovedCents {
			over := exposure - *t.ApprovedCents
			t.OverrunCents = &over
		}
	}
}

// totalsOf calcola i totali di un insieme di elementi: il primo dà l'earned value (la richiesta o il
// progetto), i budget sono quelli di tutti, i costi quelli dell'unione delle loro famiglie.
func (s *Service) totalsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, st Settings, ids []string) (*Totals, error) {
	t := &Totals{Currency: st.BaseCurrency, AlertThresholds: st.AlertThresholds, CanSeeDetails: CanRead(actor), CanEdit: actor.Has("finance.write")}
	first := ids[0]
	q := allocsql.New(tx)
	// Versioni non sostituite: approvate (correnti), in lavorazione, previsione.
	budgets, err := q.TotalsBudgets(ctx, allocsql.TotalsBudgetsParams{Ids: ids, First: first})
	if err != nil {
		return nil, err
	}
	for _, b := range budgets {
		t.Budgets = append(t.Budgets, BudgetRef{ID: b.ID, ElementKey: b.ElementKey, Restricted: b.Restricted, FiscalYear: b.FiscalYear,
			Kind: b.Kind, Version: int(b.Version), Status: b.Status, TotalCents: b.TotalCents})
	}
	t.sumBudgetKinds()
	// Consuntivo e impegnato dagli aggregati (elemento, impatti e figli).
	cats, err := q.TotalsByCategory(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range cats {
		t.ByCategory = append(t.ByCategory, CatTotal{CategoryID: c.CostCategoryID, Category: c.Category, Nature: c.Nature,
			BudgetCents: c.BudgetCents, ActualCents: c.ActualCents, CommittedCents: c.CommittedCents})
		t.ActualCents += c.ActualCents
		t.CommittedCents += c.CommittedCents
	}
	if t.CapexCents, err = q.TotalsCapex(ctx, ids); err != nil {
		return nil, err
	}
	months, err := q.TotalsByMonth(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, m := range months {
		t.ByMonth = append(t.ByMonth, MonthTotal{Month: m.Period.Format("2006-01"), ActualCents: m.ActualCents, CommittedCents: m.CommittedCents})
	}
	t.setConsumption()
	// Earned value: se attivo, l'EAC dell'ultima fotografia fa da previsione (se manca quella pubblicata).
	ev, err := q.ProjectEarnedValue(ctx, first)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	t.EVEnabled = ev.EvEnabled
	if ev.EvEnabled && t.ForecastCents == nil && ev.BacCents != nil && ev.EvCents != nil && ev.AcCents != nil && *ev.EvCents > 0 && *ev.AcCents > 0 {
		eac := int64(float64(*ev.BacCents) * float64(*ev.AcCents) / float64(*ev.EvCents)) // BAC / CPI
		src := "eac"
		t.ForecastCents, t.ForecastSource = &eac, &src
	}
	if t.ByCategory == nil {
		t.ByCategory = []CatTotal{}
	}
	if t.ByMonth == nil {
		t.ByMonth = []MonthTotal{}
	}
	if t.Budgets == nil {
		t.Budgets = []BudgetRef{}
	}
	return t, nil
}
