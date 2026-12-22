package release

import (
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/gate"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/plan"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService     = core.Service
	planService     = plan.Service
	deployService   = deploy.Service
	devboardService = devboard.Service
	metricsService  = metrics.Service
	gateService     = gate.Service
)

// Service tiene il catalogo dei rilasci: elementi, lavagna, certificazione, fascicolo per il CAB e
// ambito di competenza.
type Service struct {
	*coreService
	*planService
	*deployService
	*devboardService
	*metricsService
	*gateService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, planSvc *plan.Service, deploySvc *deploy.Service, devboardSvc *devboard.Service, metricsSvc *metrics.Service, gateSvc *gate.Service) *Service {
	return &Service{coreService: coreSvc, planService: planSvc, deployService: deploySvc, devboardService: devboardSvc, metricsService: metricsSvc, gateService: gateSvc}
}
