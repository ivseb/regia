package core

// PlanMoney è quanto costa il piano accanto ai soldi che il progetto ha.
type PlanMoney struct {
	// CostCents somma le stime che ci sono: con MissingEstimates maggiore di zero il costo vero può essere più alto.
	CostCents        int64 `json:"cost_cents"`
	Parts            int   `json:"parts"`
	MissingEstimates int   `json:"missing_estimates"`
	// ApprovedCents: il budget approvato con gli anni promessi; nullo se non ce n'è uno.
	ApprovedCents *int64 `json:"approved_cents"`
	// Empty: nel piano non c'è ancora niente, né parti né milestone.
	Empty bool `json:"-"`
}

// ReleaseCheck è ciò che chi sblocca i soldi di un progetto legge prima di farlo.
type ReleaseCheck struct {
	// Plan: quanto costa il piano e quanti soldi ci sono; assente se non c'è niente da confrontare.
	Plan *PlanMoney `json:"plan,omitempty"`
	// NotStarted: il progetto non è ancora arrivato alla fase in cui si lavora.
	NotStarted bool `json:"not_started"`
}

// Comparable dice se c'è qualcosa da confrontare: un piano che costa e un budget.
func (m PlanMoney) Comparable() bool { return m.CostCents > 0 && m.ApprovedCents != nil }

// OverCents è di quanto il piano supera il budget; zero se ci sta o se non c'è niente da confrontare.
func (m PlanMoney) OverCents() int64 {
	if !m.Comparable() {
		return 0
	}
	return max(0, m.CostCents-*m.ApprovedCents)
}
