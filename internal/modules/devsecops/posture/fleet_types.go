package posture

import "time"

// Dove sta un'applicazione sulla mappa: da dove ci si arriva, dal più aperto al più chiuso.
const (
	ZoneInternet    = "internet"
	ZoneReached     = "reached" // non è aperta, ma ci si arriva da una che lo è
	ZoneRestricted  = "restricted"
	ZoneInternal    = "internal"
	ZoneUnknown     = "unknown"
	ZoneDevelopment = "development" // non risulta ancora pubblicata
)

// Quando va fatto il lavoro di un'applicazione.
const (
	WhenLate   = "late"
	WhenWeek   = "week"
	WhenMonth  = "month"
	WhenLater  = "later"
	WhenBefore = "before" // prima di pubblicarla
	WhenNever  = "never"  // nessun controllo è mai arrivato: non si sa
	WhenFine   = "fine"
)

const (
	weekDays  = 7
	monthDays = 31
)

// Come sta un'applicazione in un ambiente.
const (
	StateGrave     = "grave"
	StateUnchecked = "unchecked" // almeno una parte gira in una versione mai controllata
	StateFine      = "fine"
)

// Place è un ambiente in cui l'applicazione gira.
type Place struct {
	Name       string   `json:"name"`
	Production bool     `json:"production"`
	State      string   `json:"state"`
	Grave      int      `json:"grave"`
	Versions   []string `json:"versions"`
	// Services: le parti installate qui; Unchecked quelle di cui nessuno ha controllato la versione.
	Services  int `json:"services"`
	Unchecked int `json:"unchecked"`
}

// AssetRef è un asset logico del catalogo.
type AssetRef struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
}

// FleetApp è un'applicazione con tutto ciò che serve a decidere se, che cosa e quando correggere.
type FleetApp struct {
	ReachApp
	Zone        string     `json:"zone"`
	When        string     `json:"when"`
	Assets      []AssetRef `json:"assets"`
	Places      []Place    `json:"places"`
	Criticality string     `json:"criticality"`
	CheckedAt   *time.Time `json:"checked_at"`
	BuiltAt     *time.Time `json:"built_at"`
	Services    int        `json:"services"`
}

// Fleet sono tutte le applicazioni che chi guarda può vedere, dalla più urgente.
type Fleet struct {
	At      time.Time  `json:"at"`
	Items   []FleetApp `json:"items"`
	Secures bool       `json:"secures"`
	// Acts: chi guarda può chiedere di accettare un rischio.
	Acts bool `json:"acts"`
	// Environments: gli ambienti in cui gira qualcosa, prima la produzione.
	Environments []string `json:"environments"`
}
