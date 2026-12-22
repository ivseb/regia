package metrics

import (
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/devboard"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService     = core.Service
	deployService   = deploy.Service
	devboardService = devboard.Service
)

// Service calcola le metriche DORA, il cruscotto del servizio e l'esito dei tentativi di
// correzione.
type Service struct {
	*coreService
	*deployService
	*devboardService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, deploySvc *deploy.Service, devboardSvc *devboard.Service) *Service {
	return &Service{coreService: coreSvc, deployService: deploySvc, devboardService: devboardSvc}
}
