package finance

import (
	"context"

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
	ReturnedCents  int64  `json:"returned_cents"` // tornato all'area alla fine del lavoro: non è più nell'approvato
	PendingCents   *int64 `json:"pending_cents"`  // versione inviata, che qualcuno deve decidere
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

	released int64 // il budget che il lavoro aveva prima di essere annullato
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
// La richiesta e il progetto che la realizza danno gli stessi numeri, perché sono un lavoro solo. Sono sempre aggregati: mai
// voci singole, persone o tariffe.
func (s *Service) RequestTotals(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Totals, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	work, err := allocsql.New(tx).WorkElements(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	totals, err := s.totalsOf(ctx, tx, actor, st, map[string][]string{el.ID: work})
	if err != nil {
		return nil, err
	}
	return totals[el.ID], nil
}

// ProjectTotals sono i totali di ogni progetto (docs/development/projects.md): i budget del progetto e quelli
// delle richieste confluite, con consuntivo e impegnato di tutta la loro discendenza (work package,
// attività, epic, impatti), contati una volta sola. requests dà, per ogni progetto, le sue richieste. Non controlla
// chi guarda: lo fa il modulo dei progetti, che decide chi vede il budget del progetto.
func (s *Service) ProjectTotals(ctx context.Context, tx pgx.Tx, actor engine.Actor, requests map[string][]string) (map[string]*Totals, error) {
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	return s.totalsOf(ctx, tx, actor, st, requests)
}

// sumBudgetKinds somma i budget per genere: approvati, in approvazione e previsione pubblicata.
func (t *Totals) sumBudgetKinds() {
	var approved, pending, forecast int64
	var hasApproved, hasPending, hasForecast bool
	for _, b := range t.Budgets {
		switch {
		case b.Kind == "forecast" && b.Status == "approved":
			forecast, hasForecast = forecast+b.TotalCents, t.ReturnedCents == 0
		case b.Kind == "forecast":
		case b.Status == "approved":
			approved, hasApproved = approved+b.TotalCents, true
		case b.Status == "submitted": // una bozza, anche se torna da un rifiuto, non aspetta nessuno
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

// keepSpent conta come approvato ciò che un lavoro annullato ha speso e ordinato dentro il budget di allora: il resto è tornato
// libero. Senza, spese regolari sembrerebbero fatte senza soldi.
func (t *Totals) keepSpent() {
	var approved int64
	if t.ApprovedCents != nil {
		approved = *t.ApprovedCents
	}
	kept := keptOf(t.released, t.ActualCents+t.CommittedCents-approved)
	if kept == 0 {
		return
	}
	approved += kept
	t.ApprovedCents, t.ReturnedCents = &approved, t.ReturnedCents+t.released-kept
}

// keptOf: quanto di un budget tornato libero resta a coprire ciò che è già speso o ordinato.
func keptOf(released, used int64) int64 { return max(0, min(released, used)) }

// setConsumption calcola consumo, esposizione e sforamento rispetto al budget approvato (se c'è e non è zero).
func (t *Totals) setConsumption() {
	if t.ApprovedCents != nil && *t.ApprovedCents > 0 {
		v := float64(t.ActualCents) * 100 / float64(*t.ApprovedCents)
		t.ConsumptionPct = &v
		exposure := t.ActualCents + t.CommittedCents
		x := float64(exposure) * 100 / float64(*t.ApprovedCents)
		t.ExposurePct = &x
		if over := exposure - *t.ApprovedCents - t.ReturnedCents; over > 0 { // chi ha restituito dei soldi non ha sforato
			t.OverrunCents = &over
		}
	}
}

// totalsOf calcola i totali di ogni elemento della mappa (la richiesta o il progetto, che dà l'earned value) insieme a
// quelli che gli appartengono: i budget sono quelli di tutti, i costi quelli dell'unione delle loro famiglie.
func (s *Service) totalsOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, st Settings, owned map[string][]string) (map[string]*Totals, error) {
	out := make(map[string]*Totals, len(owned))
	var owners, pairOwners, pairElements []string
	for owner, ids := range owned {
		out[owner] = &Totals{Currency: st.BaseCurrency, EstimateCurrency: st.BaseCurrency, AlertThresholds: st.AlertThresholds, CanSeeDetails: CanRead(actor), CanEdit: actor.Has("finance.write"),
			ByCategory: []CatTotal{}, ByMonth: []MonthTotal{}, Budgets: []BudgetRef{}}
		owners = append(owners, owner)
		for _, id := range append([]string{owner}, ids...) {
			pairOwners, pairElements = append(pairOwners, owner), append(pairElements, id)
		}
	}
	if len(owners) == 0 {
		return out, nil
	}
	q := allocsql.New(tx)
	// Versioni non sostituite: approvate (correnti), in lavorazione, previsione.
	budgets, err := q.TotalsBudgets(ctx, allocsql.TotalsBudgetsParams{OwnerIds: pairOwners, ElementIds: pairElements})
	if err != nil {
		return nil, err
	}
	for _, b := range budgets {
		t := out[b.OwnerID]
		t.ReturnedCents += b.ReturnedCents
		t.Budgets = append(t.Budgets, BudgetRef{ID: b.ID, ElementKey: b.ElementKey, Restricted: b.Restricted, FiscalYear: b.FiscalYear,
			Kind: b.Kind, Version: int(b.Version), Status: b.Status, TotalCents: b.TotalCents})
	}
	released, err := q.TotalsReleased(ctx, allocsql.TotalsReleasedParams{OwnerIds: pairOwners, ElementIds: pairElements})
	if err != nil {
		return nil, err
	}
	for _, r := range released {
		out[r.OwnerID].released = r.Cents
	}
	if err := addCosts(ctx, q, out, pairOwners, pairElements); err != nil {
		return nil, err
	}
	if err := addEstimates(ctx, q, out, pairOwners, pairElements); err != nil {
		return nil, err
	}
	values, err := q.ProjectsEarnedValue(ctx, pairElements)
	if err != nil {
		return nil, err
	}
	earned := make(map[string]allocsql.ProjectsEarnedValueRow, len(values))
	for _, ev := range values {
		earned[ev.ProjectID] = ev
	}
	for owner, t := range out {
		t.sumBudgetKinds()
		t.keepSpent()
		t.setConsumption()
		t.EVEnabled = earned[owner].EvEnabled
		// La previsione vale per tutto il lavoro: la richiesta legge quella del suo progetto e viceversa.
		for _, id := range append([]string{owner}, owned[owner]...) {
			if t.ReturnedCents == 0 { // un lavoro finito non ha più niente da prevedere
				t.forecastFrom(earned[id])
			}
		}
	}
	return out, nil
}

// addEstimates somma le stime delle richieste del lavoro. Valute diverse non si sommano: resta quella di base, o la prima.
func addEstimates(ctx context.Context, q *allocsql.Queries, out map[string]*Totals, owners, elements []string) error {
	rows, err := q.WorkEstimates(ctx, allocsql.WorkEstimatesParams{OwnerIds: owners, ElementIds: elements})
	if err != nil {
		return err
	}
	for _, r := range rows {
		if t := out[r.OwnerID]; t.EstimateHighCents == nil || r.Currency == t.Currency {
			t.EstimateLowCents, t.EstimateHighCents, t.EstimateCurrency = &r.LowCents, &r.HighCents, r.Currency
		}
	}
	return nil
}

// addCosts aggiunge consuntivo e impegnato dagli aggregati (elemento, impatti e figli), per categoria e per mese.
func addCosts(ctx context.Context, q *allocsql.Queries, out map[string]*Totals, owners, elements []string) error {
	cats, err := q.TotalsByCategory(ctx, allocsql.TotalsByCategoryParams{OwnerIds: owners, ElementIds: elements})
	if err != nil {
		return err
	}
	for _, c := range cats {
		t := out[c.OwnerID]
		t.ByCategory = append(t.ByCategory, CatTotal{CategoryID: c.CostCategoryID, Category: c.Category, Nature: c.Nature,
			BudgetCents: c.BudgetCents, ActualCents: c.ActualCents, CommittedCents: c.CommittedCents})
		t.ActualCents += c.ActualCents
		t.CommittedCents += c.CommittedCents
	}
	months, err := q.TotalsByMonth(ctx, allocsql.TotalsByMonthParams{OwnerIds: owners, ElementIds: elements})
	if err != nil {
		return err
	}
	for _, m := range months {
		t := out[m.OwnerID]
		t.ByMonth = append(t.ByMonth, MonthTotal{Month: m.Period.Format("2006-01"), ActualCents: m.ActualCents, CommittedCents: m.CommittedCents})
		t.CapexCents += m.CapexCents
	}
	return nil
}

// forecastFrom: se l'earned value è attivo, l'EAC dell'ultima fotografia fa da previsione (se manca quella pubblicata). La
// fotografia può essere vecchia: un lavoro non finisce mai sotto ciò che ha già speso e ordinato.
func (t *Totals) forecastFrom(ev allocsql.ProjectsEarnedValueRow) {
	if ev.EvEnabled && t.ForecastCents == nil && ev.BacCents != nil && ev.EvCents != nil && ev.AcCents != nil && *ev.EvCents > 0 && *ev.AcCents > 0 {
		eac := max(int64(float64(*ev.BacCents)*float64(*ev.AcCents)/float64(*ev.EvCents)), t.ActualCents+t.CommittedCents) // BAC / CPI
		src := "eac"
		t.ForecastCents, t.ForecastSource = &eac, &src
	}
}
