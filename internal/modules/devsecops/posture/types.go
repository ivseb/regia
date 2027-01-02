package posture

import (
	"encoding/json"
	"time"
)

// Filter restringe la sintesi. Area è un'unità dell'organizzazione e vale con tutto ciò che le sta sotto; Supplier è
// il nome del fornitore, o InHouse per ciò che si sviluppa in casa.
type Filter struct {
	Area     string
	Supplier string
	// Everything: tutte le applicazioni; altrimenti solo le importanti.
	Everything  bool
	Days        int
	Application string
	// Mine: le applicazioni dei team di chi guarda, anche senza il permesso di leggere tutte le vulnerabilità.
	Mine bool
}

// InHouse è il valore del filtro sul fornitore per le applicazioni sviluppate all'interno.
const InHouse = "-"

const (
	defaultDays = 30
	maxDays     = 366
	// waiverHorizonDays: una deroga che scade entro questi giorni è da rivedere.
	waiverHorizonDays = 30
	// staleDays: un controllo automatico più vecchio di così non dice più niente sulla versione in uso.
	staleDays = 30
	// silentDays: un collegamento che non manda dati da tanti giorni è fermo.
	silentDays = 3
	// trendMonths: i mesi dell'andamento.
	trendMonths = 12
)

// Application è un'applicazione con ciò che serve a riconoscerla e a sapere chi ne risponde.
type Application struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	AreaID   string `json:"area_id"`
	Area     string `json:"area"`
	Team     string `json:"team"`
	Lead     string `json:"lead"`
	Supplier string `json:"supplier"`
	// Important: criticità alta o critica, o sostiene una funzione critica.
	Important bool `json:"important"`
	// Exposed: ha un'installazione raggiungibile da Internet.
	Exposed bool `json:"exposed"`
	// Yours: chi guarda è il referente del team che ne risponde.
	Yours bool `json:"yours"`

	leadID     string
	thirdParty bool
	inUse      bool
	rated      bool
	valuable   bool
	ancestors  []string
	// planned: il catalogo la dice in progetto o in costruzione; operating: in uso.
	planned     bool
	operating   bool
	criticality string
}

// Problem è una vulnerabilità già usata in attacchi, una volta per applicazione.
type Problem struct {
	CVE       string     `json:"cve"`
	Package   string     `json:"package"`
	Summary   string     `json:"summary"`
	FixedIn   string     `json:"fixed_in"`
	FirstSeen *time.Time `json:"first_seen"`
	DueAt     *time.Time `json:"due_at"`
	Findings  []string   `json:"findings"`
	Services  []string   `json:"services"`
	// Waiver: la richiesta di accettare il rischio che aspetta una decisione, se c'è.
	Waiver string `json:"waiver,omitempty"`
	// Ransomware: usato anche da chi blocca i dati e chiede un riscatto.
	Ransomware bool `json:"ransomware"`
}

// Exploited è un'applicazione con i suoi problemi già usati in attacchi.
type Exploited struct {
	Application Application `json:"application"`
	Problems    []Problem   `json:"problems"`
	// DueAt è la scadenza più vicina fra i problemi.
	DueAt *time.Time `json:"due_at"`
	Late  bool       `json:"late"`
	Ask   *Ask       `json:"ask"`
}

// Install è una versione andata in uso senza il via libera.
type Install struct {
	ID          string      `json:"id"`
	Application Application `json:"application"`
	Service     string      `json:"service"`
	Version     string      `json:"version"`
	Environment string      `json:"environment"`
	At          time.Time   `json:"at"`
	// Asked: il via libera era stato chiesto e la risposta era no; altrimenti nessuno l'ha chiesto.
	Asked   bool            `json:"asked"`
	Reasons json.RawMessage `json:"reasons"`
	Ask     *Ask            `json:"ask"`
	// Seen: la sicurezza ne ha preso visione e non resta niente da fare.
	Seen bool `json:"seen"`
}

// Waiver è un rischio accettato, o da accettare, da rivedere.
type Waiver struct {
	ID           string      `json:"id"`
	Key          string      `json:"key"`
	Application  Application `json:"application"`
	Reason       string      `json:"reason"`
	Compensating string      `json:"compensating"`
	Until        string      `json:"until"`
	DaysLeft     int         `json:"days_left"`
	// AskedDays: quanti giorni si chiedono, dal giorno della richiesta.
	AskedDays   int      `json:"asked_days"`
	MaxDays     int      `json:"max_days"`
	Pending     bool     `json:"pending"`
	Plan        bool     `json:"plan"`
	Worst       string   `json:"worst"`
	Exploited   bool     `json:"exploited"`
	CVEs        []string `json:"cves"`
	Packages    []string `json:"packages"`
	RequestedBy string   `json:"requested_by"`
	// ByYou: l'ha chiesto chi guarda.
	ByYou       bool      `json:"by_you"`
	RequestedAt time.Time `json:"requested_at"`
	Renewals    int       `json:"renewals"`
	MaxRenewals *int      `json:"max_renewals"`
	// CanDecide: chi guarda può dare la risposta adesso; ByAdmin se lo fa solo d'ufficio. Waiting: chi deve rispondere.
	CanDecide bool     `json:"can_decide"`
	ByAdmin   bool     `json:"by_admin"`
	Waiting   []string `json:"waiting"`
	// Then: chi deve rispondere dopo; finché non l'ha fatto, il rischio non è accettato.
	Then     []string `json:"then"`
	CanRenew bool     `json:"can_renew"`
	// RenewFrom: da quando si può chiedere il rinnovo, se non è ancora il momento.
	RenewFrom string `json:"renew_from,omitempty"`
	CanRevoke bool   `json:"can_revoke"`
	// LostProtection: la protezione che fermava il problema quando il rischio è stato accettato, se non vale più.
	LostProtection string `json:"lost_protection,omitempty"`
	// NewlyExploited: dopo che il rischio è stato accettato si è saputo che il problema è usato in attacchi.
	NewlyExploited bool `json:"newly_exploited"`
	// Renewing: il rinnovo è già stato chiesto.
	Renewing bool `json:"renewing"`
	Ask      *Ask `json:"ask"`
}

// Stati di un controllo.
const (
	ControlOK     = "ok"
	ControlStale  = "stale"
	ControlNever  = "never"
	ControlExempt = "exempt"
)

// Control è un controllo di sicurezza su un'applicazione.
type Control struct {
	// Kind: libraries, code, secrets o test.
	Kind   string     `json:"kind"`
	Status string     `json:"status"`
	At     *time.Time `json:"at"`
	// Services: i componenti su cui manca o è vecchio.
	Services []string `json:"services"`
	Booked   bool     `json:"booked,omitempty"`
}

// Coverage è un'applicazione con i controlli che la riguardano.
type Coverage struct {
	Application Application `json:"application"`
	Controls    []Control   `json:"controls"`
	Complete    bool        `json:"complete"`
	Ask         *Ask        `json:"ask"`
}

// Month è un punto dell'andamento: dei problemi che andavano corretti nel mese, quanti lo sono stati in tempo.
type Month struct {
	Month  string `json:"month"`
	Due    int    `json:"due"`
	OnTime int    `json:"on_time"`
}

// AreaRow è la riga di un'area nel report.
type AreaRow struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Applications int    `json:"applications"`
	Exploited    int    `json:"exploited"`
	Unapproved   int    `json:"unapproved"`
	Waivers      int    `json:"waivers"`
	Uncovered    int    `json:"uncovered"`
	Due          int    `json:"due"`
	OnTime       int    `json:"on_time"`
}

// Decided è una deroga su cui si è già deciso.
type Decided struct {
	Key         string    `json:"key"`
	Application string    `json:"application"`
	Reason      string    `json:"reason"`
	Until       string    `json:"until"`
	Accepted    bool      `json:"accepted"`
	By          string    `json:"by"`
	At          time.Time `json:"at"`
	Comment     string    `json:"comment"`
}

// Silent è un collegamento che non manda più dati.
type Silent struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Kind   string     `json:"kind"`
	At     *time.Time `json:"at"`
	Failed bool       `json:"failed"`
}

// Deadline dice quanti problemi di un'applicazione hanno passato la scadenza e quanti ci arrivano entro il periodo.
type Deadline struct {
	Application Application `json:"application"`
	Late        int         `json:"late"`
	Soon        int         `json:"soon"`
	DueAt       *time.Time  `json:"due_at"`
}

// Option è una voce di un filtro.
type Option struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Overview è la sintesi della sicurezza.
type Overview struct {
	At   time.Time `json:"at"`
	Days int       `json:"days"`
	// Applications: quante ne guarda il filtro; Total tutte quelle in uso; Important quante di queste sono importanti.
	Applications int `json:"applications"`
	Total        int `json:"total"`
	Important    int `json:"important"`
	// Unrated: applicazioni senza criticità, che «solo importanti» non può contare.
	Unrated int `json:"unrated"`

	// Reach: quanto è urgente ciò che si raggiunge da Internet.
	Reach ReachCounts `json:"reach"`

	Exploited        []Exploited `json:"exploited"`
	ExploitedBefore  int         `json:"exploited_before"`
	Unapproved       []Install   `json:"unapproved"`
	UnapprovedBefore int         `json:"unapproved_before"`
	// GateActive: in produzione c'è almeno una regola di rilascio attiva; senza, «senza il via libera» non si può dire.
	GateActive bool       `json:"gate_active"`
	Waivers    []Waiver   `json:"waivers"`
	Coverage   []Coverage `json:"coverage"`
	Trend      []Month    `json:"trend"`
	Areas      []AreaRow  `json:"areas"`
	Decided    []Decided  `json:"decided"`
	Silent     []Silent   `json:"silent"`
	// Stopped: le applicazioni che hanno smesso di mandare dati dalla loro pipeline.
	Stopped int `json:"stopped"`
	// Deadlines c'è solo per le proprie applicazioni: chi le segue deve sapere che cosa scade, non solo i casi gravi.
	Deadlines []Deadline `json:"deadlines"`
	// Closures: ciò che qualcuno ha dichiarato «non conta» e aspetta la conferma di una seconda persona.
	Closures []Closure `json:"closures"`
	// SecondPerson: da quale gravità serve la seconda persona (off, critical, high).
	SecondPerson string `json:"second_person"`
	// PublicLists: Regia guarda da sola quali problemi sono usati in attacchi; se no vale solo ciò che dicono le analisi.
	PublicLists bool `json:"public_lists"`
	// Mine sono le applicazioni di cui chi guarda risponde, quando la sintesi è la sua.
	Mine []Application `json:"mine"`

	AreaOptions     []Option `json:"area_options"`
	SupplierOptions []string `json:"supplier_options"`
	// Secures: chi guarda lavora da sicurezza e può chiedere, chiudere e sollecitare.
	Secures bool `json:"secures"`
	Leads   bool `json:"leads"`
}

// Closure è un problema che una persona ha dichiarato «non ci riguarda» o «falso positivo»: resta aperto finché
// un'altra persona della sicurezza non conferma.
type Closure struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // statement, false_positive
	// Applications: una dichiarazione può valere per più applicazioni.
	Applications []Application `json:"applications"`
	Problem      string        `json:"problem"`
	Package      string        `json:"package"`
	Summary      string        `json:"summary"`
	// Justification è il motivo standard di una dichiarazione «non ci riguarda».
	Justification string `json:"justification"`
	Note          string `json:"note"`
	Worst         string `json:"worst"`
	Exploited     bool   `json:"exploited"`
	Author        string `json:"author"`
	// ByYou: l'ha dichiarato chi guarda.
	ByYou     bool      `json:"by_you"`
	At        time.Time `json:"at"`
	CanDecide bool      `json:"can_decide"`
	ByAdmin   bool      `json:"by_admin"`
}
