package core

// Status report del progetto.
//
// Il report è lo stesso della richiesta (status_reports, bozza → inviato → presa visione, confronto,
// export), ma la fotografia viene dai numeri del progetto, quelli che la Panoramica mostra: una sola
// funzione li calcola (projects.Numbers). Il PM parte da semafori e testi proposti dai numeri, li
// corregge e aggiunge il commento; all'invio lo sponsor (stakeholder del progetto) riceve l'avviso.
//
// Visibilità: la fotografia si scrive con gli occhi dell'autore; chi legge un report vede i titoli
// delle sole voci che può leggere e gli importi solo se vede il budget del progetto.

// ProjectData sono i numeri del progetto fotografati nel report.
type ProjectData struct {
	Signal           string   `json:"signal"`
	Reasons          []string `json:"reasons"`
	Progress         float64  `json:"progress"`
	WorkPackages     int      `json:"work_packages"`
	WorkPackagesDone int      `json:"work_packages_done"`
	Milestones       int      `json:"milestones"`
	MilestonesDone   int      `json:"milestones_done"`
	// Baseline in vigore e scostamenti.
	Baseline          *int     `json:"baseline"`
	BaselineEnd       *string  `json:"baseline_end"`
	VarianceDays      *int     `json:"variance_days"`
	VariancePct       *float64 `json:"variance_pct"`
	BudgetVariancePct *float64 `json:"budget_variance_pct"`
	ToleranceDays     int      `json:"tolerance_days"`
	ToleranceBudget   float64  `json:"tolerance_budget_pct"`
	Target            *string  `json:"target"`
	TargetKind        string   `json:"target_kind"`
	MarginDays        *int     `json:"margin_days"`
	NextMilestone     *ProjRef `json:"next_milestone"`
	// Late: work package e milestone in ritardo; OverTolerance: milestone oltre la tolleranza.
	Late          []ProjRef `json:"late"`
	OverTolerance []ProjRef `json:"over_tolerance"`
	ScopeAdded    []ProjRef `json:"scope_added"`
	ScopeRemoved  []ProjRef `json:"scope_removed"`
	Blocked       int       `json:"blocked"`
	ClaimsPending int       `json:"claims_pending"`
	Conflicts     int       `json:"conflicts"`
	OpenChanges   int       `json:"open_change_requests"`
	Risks         []ProjRef `json:"risks"`
	MissingRoles  []string  `json:"missing_roles"`
}

// ProjRef è una voce del progetto citata nel report.
type ProjRef struct {
	ID         string  `json:"id"`
	Key        string  `json:"key"`
	Title      string  `json:"title"`
	Kind       string  `json:"kind"`
	Date       *string `json:"date"`
	DaysLate   int     `json:"days_late"`
	Restricted bool    `json:"restricted,omitempty"`
}
