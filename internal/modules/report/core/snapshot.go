package core

// Snapshot è la fotografia dei dati con cui si precompila uno status report. Resta nel
// report (status_reports.data): il confronto tra due report usa i numeri di allora.
type Snapshot struct {
	AsOf           string          `json:"as_of"`
	Phase          string          `json:"phase"`
	Schedule       ScheduleData    `json:"schedule"`
	Cost           CostData        `json:"cost"`
	ReviewsLate    []LateReview    `json:"reviews_late"`
	ImpactsBlocked []BlockedImpact `json:"impacts_blocked"`
	Suggested      Suggested       `json:"suggested"`
	// Project: i numeri del progetto (solo nei report del progetto).
	Project *ProjectData `json:"project,omitempty"`
}

// ScheduleData: avanzamento dal Gantt. L'atteso pesa ogni impatto per la sua stima e per
// la parte di finestra già trascorsa; il reale conta il lavoro degli impatti rilasciati.
type ScheduleData struct {
	Start          *string   `json:"start"`
	End            *string   `json:"end"`
	DesiredDate    *string   `json:"desired_date"`
	Deadline       *string   `json:"regulatory_deadline"`
	Tasks          int       `json:"tasks"`
	TasksDone      int       `json:"tasks_done"`
	TasksScheduled int       `json:"tasks_scheduled"`
	TasksLate      int       `json:"tasks_late"`
	PlannedPct     *float64  `json:"planned_pct"`
	ActualPct      *float64  `json:"actual_pct"`
	Late           []TaskRef `json:"late"`
}

// TaskRef cita un impatto o una voce del piano nello snapshot del report, con applicazione, team e data di
// fine.
type TaskRef struct {
	// ID: la voce, per togliere il titolo a chi non la legge (report del progetto).
	ID          string  `json:"id,omitempty"`
	Key         string  `json:"key"`
	Application string  `json:"application"`
	Team        *string `json:"team"`
	End         *string `json:"end"`
}

// CostData: solo aggregati (gli stessi dei totali della richiesta) ed earned value.
type CostData struct {
	Currency       string   `json:"currency"`
	ApprovedCents  *int64   `json:"approved_cents"`
	ActualCents    int64    `json:"actual_cents"`
	CommittedCents int64    `json:"committed_cents"`
	ForecastCents  *int64   `json:"forecast_cents"`
	ConsumptionPct *float64 `json:"consumption_pct"`
	CPI            *float64 `json:"cpi"`
	SPI            *float64 `json:"spi"`
	EVAsOf         *string  `json:"ev_as_of"`
	// Hidden: chi legge non vede il budget del progetto (gli importi sono tolti).
	Hidden bool `json:"hidden,omitempty"`
}

// LateReview è una valutazione in ritardo nello snapshot: scadenza, giorni lavorativi di ritardo e se è
// obbligatoria.
type LateReview struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Team      string `json:"team"`
	Due       string `json:"due"`
	LateDays  int    `json:"late_days"` // giorni lavorativi
	Mandatory bool   `json:"mandatory"`
}

// BlockedImpact è un impatto bloccato citato nello snapshot, con il motivo.
type BlockedImpact struct {
	Key         string `json:"key"`
	Application string `json:"application"`
	Reason      string `json:"reason"`
}

// Suggested sono i semafori proposti dai dati, con i motivi; il PM li corregge.
type Suggested struct {
	Overall  string              `json:"overall"`
	Schedule string              `json:"schedule"`
	Cost     string              `json:"cost"`
	Scope    string              `json:"scope"`
	Risk     string              `json:"risk"`
	Reasons  map[string][]string `json:"reasons"`
}
