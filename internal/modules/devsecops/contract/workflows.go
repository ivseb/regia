package contract

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Workflow è una pipeline di un repository (GitHub Actions): nome, file, stato, gli eventi che la
// avviano e i nomi dei job letti dal file YAML.
type Workflow struct {
	ExternalID string    `json:"external_id"`
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	State      string    `json:"state"`
	URL        string    `json:"url"`
	UpdatedAt  time.Time `json:"updated_at"`
	Triggers   []string  `json:"triggers"`
	Jobs       []string  `json:"jobs"`
}

// Motivi per cui l'elenco dei workflow non si legge.
const (
	WorkflowsForbidden = "forbidden" // il collegamento non ha il permesso «Actions» in lettura
	WorkflowsNotFound  = "not_found" // repository non visibile al collegamento
)

// WorkflowSet è l'elenco dei workflow di un servizio, o il motivo per cui non si legge
// (Unreadable: l'elenco precedente resta ma è segnato come non aggiornato).
type WorkflowSet struct {
	Service    Service    `json:"service"`
	Items      []Workflow `json:"items"`
	Unreadable string     `json:"unreadable,omitempty"`
	At         time.Time  `json:"at"`
}

// WorkflowIngestor conserva i workflow dei servizi. Facoltativo: un Ingestor che non lo
// implementa non li conserva. Idempotente: l'elenco consegnato sostituisce il precedente.
type WorkflowIngestor interface {
	IngestWorkflows(ctx context.Context, tx pgx.Tx, actor engine.Actor, set WorkflowSet) error
}
