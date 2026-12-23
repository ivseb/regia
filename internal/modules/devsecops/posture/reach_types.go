package posture

import "time"

// Da dove si raggiunge un'applicazione, dal più aperto al più chiuso. Vuoto: nessuno l'ha detto.
const (
	ReachInternet   = "internet"
	ReachRestricted = "restricted" // da Internet, ma solo con una VPN o un accesso
	ReachInternal   = "internal"
	ReachIsolated   = "isolated"
)

// Quando va corretto un problema grave.
const (
	PriorityNow     = "now"
	PrioritySoon    = "soon"
	PriorityPlanned = "planned"
)

// Perché un'applicazione ha la sua priorità. Le frasi le scrive l'interfaccia.
const (
	WhyOpen       = "open"       // è aperta a Internet
	WhyInside     = "inside"     // è aperta a Internet, ma il problema sta in una parte che non lo è
	WhyReached    = "reached"    // ci si arriva passando da un'applicazione esposta e vulnerabile
	WhyData       = "data"       // tiene dati di persone, soldi o credenziali
	WhyImportant  = "important"  // è un'applicazione importante
	WhyKev        = "kev"        // il problema è già usato in attacchi
	WhyShielded   = "shielded"   // una protezione che vale ferma il problema
	WhyRestricted = "restricted" // da Internet solo con VPN o accesso
	WhyUnknown    = "unknown"    // nessuno ha detto da dove si raggiunge
	WhyInternal   = "internal"   // solo dalla rete interna
	WhyIsolated   = "isolated"   // non la raggiunge nessuno
)

// ReachProblem è un problema grave ancora aperto.
type ReachProblem struct {
	CVE     string `json:"cve"`
	Package string `json:"package"`
	Summary string `json:"summary"`
	FixedIn string `json:"fixed_in"`
	Kev     bool   `json:"kev"`
	// Open: sta in una parte aperta a Internet. Shielded: una protezione che vale lo ferma.
	Open     bool       `json:"open"`
	Shielded bool       `json:"shielded"`
	DueAt    *time.Time `json:"due_at"`
}

// ReachApp è un'applicazione con ciò che serve a capire quanto è a rischio.
type ReachApp struct {
	Application Application `json:"application"`
	Reach       string      `json:"reach"`
	// Unknown: almeno un'installazione in produzione non dice da dove si raggiunge.
	Unknown      bool     `json:"unknown"`
	Environments []string `json:"environments"` // dove è aperta a Internet
	Platforms    []string `json:"platforms"`
	// Protections valgono oggi; Idle ci sono ma non valgono (non bloccano, o la verifica è scaduta).
	Protections []string       `json:"protections"`
	Idle        []string       `json:"idle"`
	Data        bool           `json:"data"`
	Priority    string         `json:"priority"` // now, soon, planned; vuoto: nessun problema grave
	Why         []string       `json:"why"`
	Problems    []ReachProblem `json:"problems"` // al più maxProblems, prima i peggiori
	Grave       int            `json:"grave"`
	DueAt       *time.Time     `json:"due_at"`
	// Via: le applicazioni esposte da cui ci si arriva, se chi guarda può saperle.
	Via []string `json:"via"`
	// Ask: la richiesta di correggerla a chi ne risponde.
	Ask *Ask `json:"ask"`

	breakable bool // da Internet si può forzare
	passable  bool // chi ci arriva può andare oltre
}

// ReachBranch è un'applicazione aperta a Internet e, sotto, ciò a cui si arriva passando di lì.
type ReachBranch struct {
	ReachApp
	Reached []ReachNode `json:"reached"`
	// Frees: quante applicazioni smettono di essere raggiungibili da Internet se si corregge questa.
	Frees int `json:"frees"`
	// Total: quante se ne raggiungono in tutto.
	Total int `json:"total"`
}

// ReachNode è un'applicazione raggiunta passando da un'altra.
type ReachNode struct {
	ReachApp
	Reached []ReachNode `json:"reached"`
}

// ReachCounts sono i numeri in testa alla mappa.
type ReachCounts struct {
	Now     int `json:"now"`
	Soon    int `json:"soon"`
	Planned int `json:"planned"`
	Open    int `json:"open"`    // aperte a Internet
	Unknown int `json:"unknown"` // non si sa da dove si raggiungono
	Reached int `json:"reached"` // si raggiungono passando da un'altra
}

// ReachMap è la mappa di ciò che si raggiunge da Internet.
type ReachMap struct {
	At     time.Time   `json:"at"`
	Counts ReachCounts `json:"counts"`
	// Branches: le applicazioni da cui si può entrare. Others: quelle con un problema grave che non stanno in un ramo.
	Branches []ReachBranch `json:"branches"`
	Others   []ReachApp    `json:"others"`
	// Crossed: senza problemi gravi, ma ci si arriva da un ingresso che non è fra i rami mostrati.
	Crossed []ReachApp `json:"crossed"`
	// Healthy: aperte a Internet e senza problemi gravi.
	Healthy         []ReachApp `json:"healthy"`
	AreaOptions     []Option   `json:"area_options"`
	SupplierOptions []string   `json:"supplier_options"`
	Platforms       []string   `json:"platforms"`
	Secures         bool       `json:"secures"`

	quiet []ReachApp // niente di grave e niente da fuori
}

const (
	maxProblems = 5
	// maxSteps: oltre tre passaggi il percorso non aiuta più a decidere.
	maxSteps = 3
)
