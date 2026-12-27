package core

// ItemRef è una voce citata dalla Panoramica.
type ItemRef struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	Kind     string  `json:"kind"`
	Date     *string `json:"date"`
	DaysLate int     `json:"days_late"`
	Team     *string `json:"team"`
	Progress float64 `json:"progress"`
	State    string  `json:"state"`
	// Restricted: voce che l'attore non può leggere (senza titolo né team).
	Restricted bool `json:"restricted,omitempty"`
	// Via: per un rischio, il riferimento del progetto o della richiesta a cui è collegato (serve a toglierlo).
	Via string `json:"via,omitempty"`
	// OwnLink: per un rischio, il collegamento al progetto l'ha messo l'attore (il project manager toglie solo i suoi).
	OwnLink bool `json:"own_link,omitempty"`
	// NoAccess: per un rischio, l'attore lo vede in breve ma non può aprirlo (lettura per modulo).
	NoAccess bool `json:"no_access,omitempty"`
}

// Budget è il budget del progetto: previsto (approvato), in lavorazione, impegnato,
// speso e previsione a finire, dai budget del progetto e delle richieste confluite. Solo aggregati,
// senza voci né tariffe.
type Budget struct {
	Currency string `json:"currency"`
	// EstimateLowCents ed EstimateHighCents: la stima data dalle richieste, prima di decidere il budget.
	EstimateLowCents  *int64 `json:"estimate_low_cents,omitempty"`
	EstimateHighCents *int64 `json:"estimate_high_cents,omitempty"`
	ApprovedCents     *int64 `json:"approved_cents"`
	// ReturnedCents: quanto non è stato usato ed è tornato libero alla fine del lavoro; non è più nell'approvato.
	ReturnedCents int64 `json:"returned_cents,omitempty"`
	// UnlockedCents: con il budget a tranche (tranche.go), quanto dell'approvato è sbloccato.
	UnlockedCents  *int64   `json:"unlocked_cents,omitempty"`
	PendingCents   *int64   `json:"pending_cents,omitempty"`
	SpentCents     int64    `json:"spent_cents"`
	CommittedCents int64    `json:"committed_cents"`
	ForecastCents  *int64   `json:"forecast_cents"`
	ConsumptionPct *float64 `json:"consumption_pct,omitempty"`
	// ExposurePct: (speso + impegnato) sul previsto; OverrunCents: di quanto insieme lo superano.
	ExposurePct  *float64 `json:"exposure_pct,omitempty"`
	OverrunCents *int64   `json:"overrun_cents,omitempty"`
	// Budgets: le versioni in vigore (non sostituite), del progetto e delle richieste.
	Budgets []BudgetRef `json:"budgets,omitempty"`
}

// BudgetRef è una versione di budget che concorre a quello del progetto.
type BudgetRef struct {
	ID         string `json:"id"`
	ElementKey string `json:"element_key"`
	FiscalYear string `json:"fiscal_year"`
	Kind       string `json:"kind"`
	Version    int    `json:"version"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
}
