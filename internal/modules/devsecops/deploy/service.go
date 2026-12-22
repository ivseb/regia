package deploy

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService  = core.Service
	vulnsService = vulns.Service
	planService  = plan.Service
)

// Service riceve servizi, ambienti, rilasci e deploy dalle pipeline e ne tiene la configurazione e
// l'inventario.
type Service struct {
	*coreService
	*vulnsService
	*planService
	Upstream
}

// Upstream elenca i metodi che questo pacchetto chiama e che sono scritti in pacchetti che
// stanno sopra di lui: li fornisce il servizio del modulo, che si collega alla creazione.
// Ogni voce è una dipendenza all'indietro: toglierne una è un miglioramento.
type Upstream interface {
	DoraFacts(ctx context.Context, tx pgx.Tx, appID string, f engine.Facts) error
	ReleaseEvidence(ctx context.Context, tx pgx.Tx, actor engine.Actor, appID, releaseID, service, version, env string, production bool,
		checks []contract.CheckResult, at time.Time, releaseURL, change string) ([]string, error)
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, vulnsSvc *vulns.Service, planSvc *plan.Service) *Service {
	return &Service{coreService: coreSvc, vulnsService: vulnsSvc, planService: planSvc}
}
