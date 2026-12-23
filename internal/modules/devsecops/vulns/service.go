package vulns

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService = core.Service
)

// Service tiene il registro delle vulnerabilità: riceve report e SBOM, segue il ciclo di vita dei
// rilievi, le eccezioni, i piani di rimedio e le scadenze.
type Service struct {
	*coreService
	Upstream
}

// Upstream elenca i metodi che questo pacchetto chiama e che sono scritti in pacchetti che
// stanno sopra di lui: li fornisce il servizio del modulo, che si collega alla creazione.
// Ogni voce è una dipendenza all'indietro: toglierne una è un miglioramento.
type Upstream interface {
	ConfirmActions(ctx context.Context, tx pgx.Tx, serviceID string) (int, error)
	ClosedBy(ctx context.Context, tx pgx.Tx, items []VulnItem) error
	DeclareFromReport(ctx context.Context, tx pgx.Tx, ref SvcRef, env, version, digest string, at time.Time) error
	EnsureService(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.Service, source string, touch bool) (SvcRef, error)
	FindingPhases(ctx context.Context, tx pgx.Tx, id string) (Phases, error)
	FixStats(ctx context.Context, tx pgx.Tx) (FixStats, error)
	FixesOfFinding(ctx context.Context, tx pgx.Tx, findingID string) ([]FixItem, error)
	PhaseStats(ctx context.Context, tx pgx.Tx, actor engine.Actor, fl VulnFilter) (PhaseStats, []PhaseStats, error)
	RecheckFixes(ctx context.Context, tx pgx.Tx, serviceID, version string) error
	RefreshFindings(ctx context.Context, tx pgx.Tx, serviceID string) error
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service) *Service {
	return &Service{coreService: coreSvc}
}
