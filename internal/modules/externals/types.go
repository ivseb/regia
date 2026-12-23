// Package externals censisce i servizi che non sono nostri e che usiamo: quelli in abbonamento, quelli chiamati dalle
// applicazioni, il codice di altri nelle nostre pagine. Dice chi li usa, che dati vedono, chi ne risponde e che cosa manca.
// Li dichiara una persona o li trova una pipeline; servono ad Architettura e a DevSecOps, che si accendono da sole.
package externals

import (
	"time"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
)

// Service raccoglie le operazioni sui servizi esterni.
type Service struct{ now func() time.Time }

// New crea il servizio; now è l'orologio, sostituibile nelle prove.
func New(now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{now: now}
}

// A che punto è un servizio nel censimento.
const (
	StateNew     = "new"     // trovato da una pipeline, nessuno l'ha ancora descritto
	StateFix     = "fix"     // descritto, ma manca qualcosa
	StateOK      = "ok"      // si sa che cosa fa, che dati vede e chi ne risponde
	StateRetired = "retired" // non si usa più
	StateOurs    = "ours"    // era un indirizzo nostro
)

// List è il censimento come lo vede chi guarda.
type List struct {
	At    time.Time `json:"at"`
	Items []Item    `json:"items"`
	Areas []Area    `json:"areas"`
	// Manages: chi guarda può cambiare ogni servizio. Adds: può aggiungerne uno e dire che lo usano le sue applicazioni.
	Manages bool `json:"manages"`
	Adds    bool `json:"adds"`
	// Registry: c'è il registro dei fornitori e chi guarda lo legge, quindi un servizio si può collegare al suo contratto.
	Registry bool `json:"registry"`
}

// Area è un'area dell'organizzazione con almeno un'applicazione che usa un servizio esterno.
type Area struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Item è un servizio esterno.
type Item struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Provider  string    `json:"provider"`
	Way       string    `json:"way"`
	Purpose   string    `json:"purpose"`
	People    string    `json:"people"`
	DataLevel string    `json:"data_level"`
	Data      string    `json:"data"`
	Region    string    `json:"region"`
	OwnerID   string    `json:"owner_id"`
	Owner     string    `json:"owner"`
	Agreement Agreement `json:"agreement"`
	Addresses []string  `json:"addresses"`
	State     string    `json:"state"`
	Gaps      []Gap     `json:"gaps"`
	Uses      []Use     `json:"uses"`
	// Hidden: lo usano anche applicazioni riservate che chi guarda non può vedere.
	Hidden bool `json:"hidden"`
	// Loose: parti trovate da una pipeline che non sono ancora collegate a un'applicazione.
	Loose []string `json:"loose"`
	// Found: una pipeline l'ha visto. StillFound: c'è ancora secondo l'ultimo controllo, l'ultima volta il LastFound.
	Found      bool       `json:"found"`
	StillFound bool       `json:"still_found"`
	FirstFound *time.Time `json:"first_found"`
	LastFound  *time.Time `json:"last_found"`
	// GoneAt: il controllo che non l'ha più trovato da nessuna parte.
	GoneAt   *time.Time `json:"gone_at"`
	Status   *Note      `json:"status"`
	Accepted *Note      `json:"accepted"`
	Ask      *Ask       `json:"ask"`
	// Edits: chi guarda può descriverlo. Yours: ne risponde, gliel'hanno chiesto o lo usa una sua applicazione.
	Edits bool `json:"edits"`
	Yours bool `json:"yours"`
}

// Agreement è l'accordo con il fornitore: scritto qui, o letto dal registro dei fornitori se il servizio è collegato.
type Agreement struct {
	Kind  string `json:"kind"`
	Ref   string `json:"ref"`
	Until string `json:"until"`
	// ProviderID e i due che seguono: il fornitore del registro. Vuoti per chi non lo può leggere.
	ProviderID string `json:"provider_id"`
	Provider   string `json:"provider"`
	Contracts  int    `json:"contracts"`
	// FromRegistry: la scadenza viene dai contratti del registro, quindi non si cambia da qui.
	FromRegistry bool `json:"from_registry"`
}

// Gap è qualcosa che manca. Accepted: qualcuno ha scritto perché va bene così.
type Gap struct {
	Code     string `json:"code"`
	Accepted bool   `json:"accepted"`
}

// Use è un'applicazione che usa il servizio.
type Use struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Title       string `json:"title"`
	Criticality string `json:"criticality"`
	AreaID      string `json:"area_id"`
	Area        string `json:"area"`
	Lead        string `json:"lead"`
	// Yours: chi guarda risponde dell'applicazione, quindi può dire se lo usa o no.
	Yours bool `json:"yours"`
	// Declared: l'ha detto una persona. Environments: dove l'ha trovato una pipeline, vuoto per la build.
	Declared     bool       `json:"declared"`
	Found        bool       `json:"found"`
	Environments []string   `json:"environments"`
	LastFound    *time.Time `json:"last_found"`
	GoneAt       *time.Time `json:"gone_at"`
}

// Note è una decisione con chi l'ha presa e perché.
type Note struct {
	By   string     `json:"by"`
	At   *time.Time `json:"at"`
	Text string     `json:"text"`
}

// Ask è la richiesta di sistemare un servizio. SettledAt: da quando non manca più niente.
type Ask struct {
	To        string     `json:"to"`
	ToYou     bool       `json:"to_you"`
	By        string     `json:"by"`
	At        *time.Time `json:"at"`
	Message   string     `json:"message"`
	SettledAt *time.Time `json:"settled_at"`
}

// manages: chi cura il catalogo o la sicurezza descrive ogni servizio.
func manages(a engine.Actor) bool {
	return a.Has(rbac.TenantAdmin) || a.Has(rbac.ArchWrite) || a.Has(rbac.DevsecopsAdmin) || a.Has(rbac.DevsecopsVuln)
}

func event(actor engine.Actor, action, id string) audit.Event {
	return audit.Event{Action: "external_service." + action, EntityType: "external_service", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
}
