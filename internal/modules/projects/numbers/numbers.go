package numbers

import (
	"math"

	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/plan"
)

// Numbers sono i numeri del progetto, uguali ovunque (Panoramica, elenco, fatti, status report).
type Numbers struct {
	Progress float64 `json:"progress"`
	// Date di previsione (inviluppo delle voci), di baseline ed effettive.
	Start         *string `json:"start"`
	End           *string `json:"end"`
	BaselineStart *string `json:"baseline_start"`
	BaselineEnd   *string `json:"baseline_end"`
	// Baseline in vigore (numero) e scostamento della fine prevista da quella di baseline, in
	// giorni lavorativi e in percentuale della durata di baseline.
	Baseline     *int     `json:"baseline"`
	VarianceDays *int     `json:"variance_days"`
	VariancePct  *float64 `json:"variance_pct"`
	// Oltre le tolleranze: milestone (DaysLate è lo scostamento), fine del progetto e budget.
	Tolerance        core.Tolerance `json:"tolerance"`
	OverTolerance    []core.ItemRef `json:"over_tolerance"`
	EndOverTolerance bool           `json:"end_over_tolerance"`
	// BudgetVariancePct: costo previsto (o approvato) rispetto alla baseline, solo a chi vede il budget.
	BudgetVariancePct   *float64 `json:"budget_variance_pct"`
	BudgetOverTolerance bool     `json:"budget_over_tolerance"`
	ActualStart         *string  `json:"actual_start"`
	ActualEnd           *string  `json:"actual_end"`
	// Target e margine in giorni lavorativi (negativo = oltre la scadenza).
	Target     *string `json:"target"`
	TargetKind string  `json:"target_kind"`
	MarginDays *int    `json:"margin_days"`

	WorkPackages     int            `json:"work_packages"`
	WorkPackagesDone int            `json:"work_packages_done"`
	Milestones       int            `json:"milestones"`
	MilestonesDone   int            `json:"milestones_done"`
	ByMode           []ModeStat     `json:"by_mode"`
	NextMilestone    *core.ItemRef  `json:"next_milestone"`
	Late             []core.ItemRef `json:"late"`
	Blocked          []Blocked      `json:"blocked"`
	// Fornitori e componenti condivisi: SAL da accettare, deliverable consegnati da
	// accettare e conflitti con altri progetti sulla stessa applicazione.
	ClaimsPending int             `json:"claims_pending"`
	Conflicts     []core.Conflict `json:"conflicts"`
	// ExternalLate: dipendenze da milestone di altri progetti previste oltre la data che serve.
	ExternalLate []core.CrossDep `json:"external_late"`
	// Change request aperte e rischi collegati al progetto o alle sue richieste.
	OpenChangeRequests int            `json:"open_change_requests"`
	Risks              []core.ItemRef `json:"risks"`
	MissingRoles       []core.RoleRef `json:"missing_roles"`
	// Perimetro: work package e milestone nati dopo la baseline in vigore (ScopeAdded) e
	// quelli della baseline poi annullati o tolti dal piano (ScopeRemoved). Contano come scostamento.
	ScopeAdded   []core.ItemRef `json:"scope_added"`
	ScopeRemoved []core.ItemRef `json:"scope_removed"`
	// Budget del progetto: i budget del progetto e delle sue richieste, con consuntivo e
	// impegnato; nil per chi non lo vede. BudgetVisible dice se l'attore vede il budget, anche vuoto.
	Budget        *core.Budget `json:"budget"`
	BudgetVisible bool         `json:"budget_visible"`
	// PlanMoney: quanto costa il piano e quanti soldi ci sono; nil se non c'è niente da confrontare o chi guarda non vede il budget.
	PlanMoney *core.PlanMoney `json:"plan_money,omitempty"`
	// SpendAhead: le percentuali del motivo spend_ahead (consumo del budget molto più avanti del lavoro).
	SpendAhead *SpendAhead `json:"spend_ahead,omitempty"`
	// Signal: green | amber | red | none (piano vuoto); Reasons sono i codici del perché.
	Signal  string   `json:"signal"`
	Reasons []string `json:"reasons"`
	// Quality: semaforo di qualità (green | amber | red | none) e i motivi (quality.go).
	Quality        string   `json:"quality"`
	QualityReasons []string `json:"quality_reasons"`
	// Coherence: ciò che non torna tra progetto, work package, richieste e date (consistency.go).
	// Solo nella Panoramica (Numbers); altrove resta vuoto.
	Coherence []plan.Coherence `json:"coherence"`
}

// spendAheadPoints: di quanti punti il consumo del budget può superare l'avanzamento prima del giallo.
const spendAheadPoints = 25

// SpendAhead: percentuale di budget speso e di lavoro fatto, per dire il motivo con i numeri.
type SpendAhead struct {
	ConsumptionPct int `json:"consumption_pct"`
	ProgressPct    int `json:"progress_pct"`
}

// ApplySpendAhead: si è speso molto più di quanto il lavoro sia avanzato: giallo, mai rosso.
func ApplySpendAhead(n *Numbers) {
	if n.Budget == nil || n.Budget.ConsumptionPct == nil || *n.Budget.ConsumptionPct-n.Progress <= spendAheadPoints {
		return
	}
	n.Reasons = append(n.Reasons, "spend_ahead")
	n.SpendAhead = &SpendAhead{ConsumptionPct: int(math.Round(*n.Budget.ConsumptionPct)), ProgressPct: int(math.Round(n.Progress))}
	if n.Signal == "green" {
		n.Signal = "amber"
	}
}

// ModeStat: quanti work package per modo di consegna e il loro avanzamento.
type ModeStat struct {
	Mode     string  `json:"mode"`
	Count    int     `json:"count"`
	Progress float64 `json:"progress"`
}

// Blocked è una voce che aspetta un predecessore non chiuso (waiting) o che non rispetta
// una dipendenza (violated).
type Blocked struct {
	Item    core.ItemRef `json:"item"`
	WaitsOn core.ItemRef `json:"waits_on"`
	Reason  string       `json:"reason"` // waiting | violated
	Kind    string       `json:"dep_kind"`
}

// ItemRefOf riduce una voce del piano al riferimento breve usato nei numeri.
func ItemRefOf(it *core.Item) core.ItemRef {
	return core.ItemRef{ID: it.ID, Key: it.Key, Title: it.Title, Kind: it.Kind, Team: it.Team, Progress: it.Progress, State: it.State, Date: it.End, Restricted: it.Restricted}
}
