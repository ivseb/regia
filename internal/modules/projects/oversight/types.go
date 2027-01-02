package oversight

// Stati di un progetto per chi governa, dal più urgente.
const (
	Stalled = "stalled" // qualcuno doveva muoversi e il passaggio è fermo
	AtRisk  = "at_risk" // tempi, soldi o piano oltre i limiti
	Watch   = "watch"   // manca qualcosa che non ferma il lavoro
	Regular = "ok"
)

var severity = map[string]int{Stalled: 3, AtRisk: 2, Watch: 1, Regular: 0}

// Cambiamenti rispetto all'ultima fotografia.
const (
	ChangeNew       = "new"
	ChangeWorse     = "worse"
	ChangeRecovered = "recovered"
)

// Overview è tutto ciò che la pagina mostra sui progetti aperti che la persona può leggere.
type Overview struct {
	Projects []Project `json:"projects"`
	Waits    []Wait    `json:"waits"`
	Skips    []Skip    `json:"skips"`
	Missing  []Missing `json:"missing"`
	// Since: quando si è fatto il punto l'ultima volta; nil se mai.
	Since *string `json:"since"`
	// CanAct: può sollecitare e segnare le riletture; CanMark: può fare il punto.
	CanAct  bool `json:"can_act"`
	CanMark bool `json:"can_mark"`
}

// Named è una persona o un reparto con cui filtrare.
type Named struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Project è un progetto con lo stato, i motivi e i conti dei passi.
type Project struct {
	ID           string  `json:"id"`
	Key          string  `json:"key"`
	Title        string  `json:"title"`
	Coordinators []Named `json:"coordinators"`
	Departments  []Named `json:"departments"`
	Phase        string  `json:"phase"`
	// Days: giorni lavorativi nella fase; MaxDays: il limite del processo, 0 se non c'è.
	Days    int      `json:"days"`
	MaxDays int      `json:"max_days"`
	State   string   `json:"state"`
	Change  string   `json:"change,omitempty"`
	Reasons []Reason `json:"reasons"`
	Next    *Next    `json:"next"`
	Counts  Counts   `json:"counts"`
}

// Reason è un motivo per guardare il progetto: un codice con i suoi dati, la frase la scrive l'interfaccia.
type Reason struct {
	Code string `json:"code"`
	// What: che cosa (la valutazione, la fase, i documenti); Who: il team o il ruolo che deve muoversi.
	What  string `json:"what,omitempty"`
	Who   string `json:"who,omitempty"`
	Days  int    `json:"days,omitempty"`
	Limit int    `json:"limit,omitempty"`
	Count int    `json:"count,omitempty"`
}

// Next è la prossima cosa attesa su un progetto in regola.
type Next struct {
	Kind string `json:"kind"` // milestone | wait | phase
	What string `json:"what"`
	Date string `json:"date,omitempty"`
}

// Counts sono i passi dovuti finora, per come sono andati.
type Counts struct {
	Due     int `json:"due"`
	OnTime  int `json:"on_time"`
	Late    int `json:"late"`
	Skipped int `json:"skipped"`
	Missed  int `json:"missed"`
}

// Wait è una cosa che qualcuno deve fare perché il progetto vada avanti.
type Wait struct {
	// Kind e ID dicono che cosa sollecitare.
	Kind      string `json:"kind"` // review | compile | approval | passage
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	What      string `json:"what"`
	// Part: la parte del progetto, se non è il progetto intero.
	Part string `json:"part,omitempty"`
	// Who: il team, il ruolo o l'organo; vuoto se spetta solo a persone. Coordinator: spetta a chi coordina il progetto.
	Who         string `json:"who"`
	Coordinator bool   `json:"coordinator,omitempty"`
	// People: le persone, solo se sono in ritardo.
	People []string `json:"people,omitempty"`
	Days   int      `json:"days"`
	Limit  int      `json:"limit"`
	Late   int      `json:"late"`
	// Holds: la fase in cui il progetto non può entrare finché manca; vuoto se non ferma un passaggio.
	Holds    string `json:"holds,omitempty"`
	Reminded bool   `json:"reminded"`

	blocking bool
	due      string
}

// Skip è un passo che qualcuno ha deciso di saltare, con il motivo scritto.
type Skip struct {
	Kind      string `json:"kind"` // passage | waiver | by_admin
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	// What: la fase di arrivo, la fase del piano o l'azione d'ufficio; Detail: i controlli aperti.
	What   string   `json:"what"`
	Detail []string `json:"detail"`
	Date   string   `json:"date"`
	Who    string   `json:"who"`
	Reason string   `json:"reason"`
	ReadAt *string  `json:"read_at"`
}

// Missing è un passo dovuto che nessuno ha fatto e nessuno ha deciso di saltare.
type Missing struct {
	ProjectID string `json:"project_id"`
	Step
}

// Esiti di un passo.
const (
	OnTime  = "on_time"
	LateOK  = "late"
	Skipped = "skipped"
	Missed  = "missed"
	Open    = "open"
)

// Step è un passo del percorso di un progetto, per com'è andato.
type Step struct {
	Kind   string `json:"kind"` // gate | phase | review | approval | plan_gate | document | report | role
	What   string `json:"what"`
	Part   string `json:"part,omitempty"`
	Status string `json:"status"`
	Who    string `json:"who,omitempty"`
	// Coordinator: spetta a chi coordina il progetto.
	Coordinator bool     `json:"coordinator,omitempty"`
	People      []string `json:"people,omitempty"`
	Days        int      `json:"days,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	Late        int      `json:"late,omitempty"`
	Date        string   `json:"date,omitempty"`
	Reason      string   `json:"reason,omitempty"`
}

// StepGroup raccoglie i passi di una fase del percorso, o quelli del piano.
type StepGroup struct {
	Kind    string `json:"kind"` // phase | plan | documents
	Name    string `json:"name"`
	Current bool   `json:"current"`
	Steps   []Step `json:"steps"`
}

// Path è il percorso seguito da un progetto.
type Path struct {
	ID     string      `json:"id"`
	Key    string      `json:"key"`
	Title  string      `json:"title"`
	Counts Counts      `json:"counts"`
	Groups []StepGroup `json:"groups"`
}

// Times sono i tempi dell'organizzazione, sui team e sulle fasi.
type Times struct {
	Months int         `json:"months"`
	Teams  []TeamTime  `json:"teams"`
	Phases []PhaseTime `json:"phases"`
}

// TeamTime è quanto ci mette un team a rispondere. Coordinator: la riga di chi compila i questionari.
type TeamTime struct {
	Team        string `json:"team"`
	Coordinator bool   `json:"coordinator,omitempty"`
	// Type: la valutazione più frequente, per aprirne i tempi nella configurazione.
	Type    string `json:"type"`
	Median  int    `json:"median"`
	Limit   int    `json:"limit"`
	Answers int    `json:"answers"`
	InTime  int    `json:"in_time"`
}

// PhaseTime è quanto restano i progetti in una fase.
type PhaseTime struct {
	Process string `json:"process,omitempty"`
	Phase   string `json:"phase"`
	// Median: nil se nessun progetto ne è uscito nel periodo.
	Median  *int     `json:"median"`
	MaxDays int      `json:"max_days"`
	Over    []string `json:"over"`
}
