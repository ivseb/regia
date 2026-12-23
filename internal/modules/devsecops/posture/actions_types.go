package posture

import "time"

// Come è finita una richiesta.
const (
	OutcomeChecked   = "checked"   // un controllo non trova più il problema
	OutcomeAccepted  = "accepted"  // il rischio è stato accettato, o il problema non conta
	OutcomeSeen      = "seen"      // la sicurezza ha visto la risposta
	OutcomeWithdrawn = "withdrawn" // la sicurezza l'ha ritirata
)

// A che punto è una richiesta.
const (
	StateSent        = "sent"
	StateTaken       = "taken"
	StateBack        = "back"        // data per fatta, ma un controllo l'ha trovata ancora
	StateTime        = "time"        // chi risponde chiede più tempo
	StateAnswered    = "answered"    // c'è una risposta da leggere
	StateDone        = "done"        // fatta: manca il controllo
	StateUnconfirmed = "unconfirmed" // fatta da giorni, e nessun controllo l'ha confermato
	StateClosed      = "closed"
)

// Chi deve fare il prossimo passo.
const (
	WaitsSecurity = "security"
	WaitsOwner    = "owner"
	WaitsCheck    = "check"
)

const (
	// unconfirmedDays: dopo tanti giorni senza un controllo, è la sicurezza a dover guardare perché.
	unconfirmedDays = 7
	// recentDays: per quanto si rivede ciò che è finito.
	recentDays = 30
)

// Action è una richiesta della sicurezza con ciò che serve a seguirla.
type Action struct {
	Ask
	Application Application `json:"application"`
	State       string      `json:"state"`
	Waits       string      `json:"waits"`
	// Yours: il prossimo passo tocca a chi guarda. ByYou: l'ha chiesta chi guarda.
	Yours bool `json:"yours"`
	ByYou bool `json:"by_you"`
	// Owns: chi guarda risponde dell'applicazione.
	Owns bool `json:"owns"`
	Late bool `json:"late"`
	// About: la versione o la deroga di cui si parla.
	About string `json:"about"`
	// Fixes: gli aggiornamenti chiesti. Total e Left: quanti problemi erano e quanti ne restano, in Where.
	Fixes []Fix    `json:"fixes"`
	Total int      `json:"total"`
	Left  int      `json:"left"`
	Where []string `json:"where"`
}

// WaiverOutcome è un rischio accettato o rifiutato di recente.
type WaiverOutcome struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Application Application `json:"application"`
	Accepted    bool        `json:"accepted"`
	Until       string      `json:"until"`
	Packages    []string    `json:"packages"`
	RequestedBy string      `json:"requested_by"`
	ByYou       bool        `json:"by_you"`
	RequestedAt time.Time   `json:"requested_at"`
	DecidedAt   *time.Time  `json:"decided_at"`
}

// Run è ciò che si è fatto partire da un pulsante: un'analisi, la preparazione di una correzione.
type Run struct {
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Application Application `json:"application"`
	Service     string      `json:"service"`
	Package     string      `json:"package"`
	Environment string      `json:"environment"`
	Status      string      `json:"status"`
	Reason      string      `json:"reason"`
	URL         string      `json:"url"`
	RequestedBy string      `json:"requested_by"`
	ByYou       bool        `json:"by_you"`
	At          time.Time   `json:"at"`
	FinishedAt  *time.Time  `json:"finished_at"`
}

// Actions è tutto ciò che è stato chiesto sulle applicazioni che chi guarda può vedere, e com'è andata.
type Actions struct {
	At       time.Time       `json:"at"`
	Asks     []Action        `json:"asks"`
	Waivers  []Waiver        `json:"waivers"`  // rischi da accettare o rifiutare
	Closures []Closure       `json:"closures"` // problemi dichiarati non contare, da confermare
	Decided  []WaiverOutcome `json:"decided"`
	Runs     []Run           `json:"runs"`
	Secures  bool            `json:"secures"`
}

// StepInput è un passo di una richiesta. Chi risponde: take, done, time (con Until e Note). La sicurezza: grant, refuse
// (con Note), seen, withdraw.
type StepInput struct {
	Step  string `json:"step"`
	Note  string `json:"note"`
	Until string `json:"until"`
}
