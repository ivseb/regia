package remedy

import (
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/release"
	"regia/internal/modules/devsecops/vulns"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService     = core.Service
	vulnsService    = vulns.Service
	deployService   = deploy.Service
	devboardService = devboard.Service
	releaseService  = release.Service
)

// Service guida la bonifica: campagne, correzioni, interventi, aggiornamenti delle dipendenze e
// terze parti.
type Service struct {
	*coreService
	*vulnsService
	*deployService
	*devboardService
	*releaseService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, vulnsSvc *vulns.Service, deploySvc *deploy.Service, devboardSvc *devboard.Service, releaseSvc *release.Service) *Service {
	return &Service{coreService: coreSvc, vulnsService: vulnsSvc, deployService: deploySvc, devboardService: devboardSvc, releaseService: releaseSvc}
}
