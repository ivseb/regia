package devboard

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/vulns"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService   = core.Service
	vulnsService  = vulns.Service
	deployService = deploy.Service
)

// Service compone le lavagne per servizio: esecuzioni, rami, installazioni e matrice degli
// ambienti.
type Service struct {
	*coreService
	*vulnsService
	*deployService
	Upstream
}

// Upstream elenca i metodi che questo pacchetto chiama e che sono scritti in pacchetti che
// stanno sopra di lui: li fornisce il servizio del modulo, che si collega alla creazione.
// Ogni voce è una dipendenza all'indietro: toglierne una è un miglioramento.
type Upstream interface {
	OpenUpdates(ctx context.Context, tx pgx.Tx, serviceIDs []string) ([]DependencyUpdate, error)
	TemporaryEnvs(ctx context.Context, tx pgx.Tx, board []*BoardService) ([]TemporaryEnv, error)
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, vulnsSvc *vulns.Service, deploySvc *deploy.Service) *Service {
	return &Service{coreService: coreSvc, vulnsService: vulnsSvc, deployService: deploySvc}
}
