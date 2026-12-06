package contract

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Motori degli aggiornamenti delle dipendenze letti dai connettori.
const (
	EngineRenovate   = "renovate"
	EngineDependabot = "dependabot"
)

// UpdateEngines sono i motori che un connettore consegna sempre (anche vuoti, per chiudere).
var UpdateEngines = []string{EngineRenovate, EngineDependabot}

// DependencyUpdates è l'elenco completo degli aggiornamenti delle dipendenze aperti da un motore
// (Renovate, Dependabot) per un servizio: di solito le pull request aperte dal robot. Chi manca
// dall'elenco si chiude, ma solo tra quelli dello stesso motore: gli aggiornamenti mandati da
// altri (per esempio il CI con un altro motore) restano come sono.
type DependencyUpdates struct {
	Service Service            `json:"service"`
	Engine  string             `json:"engine"` // renovate | dependabot
	Updates []DependencyUpdate `json:"updates"`
}

// DependencyUpdate è un aggiornamento aperto. Ref è il nome del branch della pull request: lo
// stesso che manda il CI, così lo stesso aggiornamento non compare due volte.
type DependencyUpdate struct {
	Ref        string `json:"ref"`
	Title      string `json:"title,omitempty"`
	URL        string `json:"url,omitempty"`
	UpdateType string `json:"update_type,omitempty"` // patch | minor | major | digest | pin | lockfile | other
	// State: open (predefinito: c'è la pull request) | pending_approval (trovato dal robot, la
	// proposta si apre quando qualcuno la chiede dal suo cruscotto).
	State     string              `json:"state,omitempty"`
	OpenedAt  time.Time           `json:"opened_at,omitzero"`
	Automerge bool                `json:"automerge,omitempty"`
	Packages  []DependencyPackage `json:"packages"`
}

// DependencyPackage è un pacchetto toccato da un aggiornamento.
type DependencyPackage struct {
	Name    string `json:"name"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	DepType string `json:"dep_type,omitempty"` // es. require, dependencies, devDependencies, overrides
}

// DependencyUpdateIngestor salva gli aggiornamenti delle dipendenze aperti. Facoltativa come
// CommitIngestor: un Ingestor che non la implementa non li conserva. Un elenco vuoto chiude gli
// aggiornamenti ancora aperti di quel motore (se non ce ne sono, non scrive niente).
type DependencyUpdateIngestor interface {
	IngestDependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DependencyUpdates) error
}

// RenovateConfigRead è quello che un connettore sa della configurazione di Renovate di un
// servizio: il file del ramo principale, riletto quando il ramo cambia (File nil: non riletto),
// e i numeri delle pull request aperte del repository quando l'elenco è completo (OpenPulls nil:
// non noto), che dicono se le pull request della configurazione proposte da Regia sono ancora
// aperte.
type RenovateConfigRead struct {
	Service   Service       `json:"service"`
	File      *RenovateFile `json:"file"`
	OpenPulls []int         `json:"open_pulls"`
	// At: quando è stato letto l'elenco delle pull request (una proposta più recente non si tocca).
	At time.Time `json:"at"`
}

// RenovateFile è il file letto. Found falso: letto, il file non c'è.
type RenovateFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Found   bool   `json:"found"`
}

// RenovateConfigIngestor salva quello che il connettore ha letto. Facoltativa come
// DependencyUpdateIngestor.
type RenovateConfigIngestor interface {
	IngestRenovateConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RenovateConfigRead) error
}
