package contract

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Branch è un ramo, o la pull request aperta su quel ramo. Niente autore: si seguono i rami, non le
// persone; Origin dice solo se l'ha aperto una persona o un robot.
type Branch struct {
	Ref    string `json:"ref"`
	Kind   string `json:"kind"` // branch | pull_request
	Number int    `json:"number,omitempty"`
	Title  string `json:"title,omitempty"`
	Target string `json:"target,omitempty"` // il ramo di destinazione: termine di paragone delle vulnerabilità
	State  string `json:"state"`            // open | draft | merged | closed | deleted
	Origin string `json:"origin,omitempty"` // person | bot
	Commit string `json:"commit,omitempty"`
	Ahead  *int   `json:"ahead,omitempty"`
	Behind *int   `json:"behind,omitempty"`
	// Default: è il ramo principale. Environment: l'ambiente che il ramo alimenta, se ce n'è uno.
	Default     bool       `json:"default,omitempty"`
	Environment string     `json:"environment,omitempty"`
	OpenedAt    *time.Time `json:"opened_at,omitempty"`
	At          time.Time  `json:"at"` // l'ultima attività
	URL         string     `json:"url,omitempty"`
}

// BranchSet sono i rami di un servizio. Complete: l'elenco è completo, e ciò che manca si considera chiuso.
type BranchSet struct {
	Service  Service  `json:"service"`
	Complete bool     `json:"complete,omitempty"`
	Items    []Branch `json:"items"`
}

// BranchIngestor salva i rami letti da un connettore. Facoltativa come CommitIngestor.
type BranchIngestor interface {
	IngestBranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BranchSet) error
}

// CodeFinding è un rilievo che non riguarda una libreria: un segreto, un errore nel codice o nella
// configurazione, una licenza. Il valore di un segreto non si manda e non si conserva mai.
type CodeFinding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity,omitempty"` // critical | high | medium | low
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Summary  string `json:"summary,omitempty"`
	URL      string `json:"url,omitempty"`
	// Validity: per un segreto, se funziona ancora (valid, invalid, unknown). Il valore non si manda mai.
	Validity string `json:"validity,omitempty"`
	// Expected e Actual: per una configurazione, che cosa ci dovrebbe essere e che cosa c'è.
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
	Platform string `json:"platform,omitempty"` // Dockerfile, Terraform, Kubernetes…
	Group    string `json:"group,omitempty"`    // l'argomento della regola
	// ToolState: che cosa ne ha deciso chi usa lo strumento (not_exploitable, confirmed…). Regia lo mostra e basta.
	ToolState string `json:"tool_state,omitempty"`
	// Fingerprint: un identificativo che resta lo stesso se la riga si sposta. Facoltativo.
	Fingerprint string `json:"fingerprint,omitempty"`
}

// CodeScan è il risultato di un'analisi di una categoria. Report è un file SARIF 2.1.0; in alternativa
// Findings ha l'elenco già semplice.
type CodeScan struct {
	Service   Service         `json:"service"`
	Category  string          `json:"category"` // secret | code | config | license
	Scanner   string          `json:"scanner,omitempty"`
	Branch    string          `json:"branch,omitempty"`
	Version   string          `json:"version,omitempty"`
	Commit    string          `json:"commit,omitempty"`
	ScannedAt time.Time       `json:"scanned_at"`
	Report    json.RawMessage `json:"report,omitempty"`
	Findings  []CodeFinding   `json:"findings,omitempty"`
	Imported  bool            `json:"-"` // come in VulnReport
}

// Stage è una tappa del percorso di un servizio, con il nome che le dà chi lo gestisce.
type Stage struct {
	Name string `json:"name"`
	Kind string `json:"kind"`          // branch | environment | approval | release
	Ref  string `json:"ref,omitempty"` // il ramo o l'ambiente
}

// Lifecycle è il percorso di un servizio. Serve solo quando un passaggio non lascia traccia negli altri eventi.
type Lifecycle struct {
	Service Service `json:"service"`
	Stages  []Stage `json:"stages"`
}
