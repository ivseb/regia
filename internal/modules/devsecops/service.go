package devsecops

import (
	"regia/internal/modules/devsecops/connect"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/flow"
	"regia/internal/modules/devsecops/gate"
	"regia/internal/modules/devsecops/hosting"
	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/ops"
	"regia/internal/modules/devsecops/pipeline"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/posture"
	"regia/internal/modules/devsecops/release"
	"regia/internal/modules/devsecops/remedy"
	"regia/internal/modules/devsecops/vulns"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService     = core.Service
	vulnsService    = vulns.Service
	planService     = plan.Service
	deployService   = deploy.Service
	opsService      = ops.Service
	pipelineService = pipeline.Service
	devboardService = devboard.Service
	metricsService  = metrics.Service
	gateService     = gate.Service
	releaseService  = release.Service
	remedyService   = remedy.Service
	postureService  = posture.Service
	flowService     = flow.Service
	hostingService  = hosting.Service
	connectService  = connect.Service
)

// Service è il servizio del modulo: riunisce quelli dei sottopacchetti, così chi lo usa da fuori
// trova ogni metodo qui. Implementa contract.Ingestor e contract.ServiceIngestor.
type Service struct {
	*coreService
	*vulnsService
	*planService
	*deployService
	*opsService
	*pipelineService
	*devboardService
	*metricsService
	*gateService
	*releaseService
	*remedyService
	*postureService
	*flowService
	*hostingService
	*connectService
}

// newService crea i servizi dei sottopacchetti dal basso verso l'alto e li riunisce.
func newService() *Service {
	s := &Service{}
	s.coreService = &core.Service{}
	s.vulnsService = vulns.New(s.coreService)
	s.planService = plan.New(s.coreService)
	s.deployService = deploy.New(s.coreService, s.vulnsService, s.planService)
	s.opsService = ops.New(s.coreService)
	s.pipelineService = pipeline.New(s.coreService, s.vulnsService, s.deployService)
	s.devboardService = devboard.New(s.coreService, s.vulnsService, s.deployService)
	s.metricsService = metrics.New(s.coreService, s.deployService, s.devboardService)
	s.gateService = gate.New(s.coreService)
	s.releaseService = release.New(s.coreService, s.planService, s.deployService, s.devboardService, s.metricsService, s.gateService)
	s.remedyService = remedy.New(s.coreService, s.vulnsService, s.deployService, s.devboardService, s.releaseService)
	s.postureService = posture.New(s.coreService, s.vulnsService)
	s.hostingService = hosting.New(s.coreService, s.vulnsService, s.devboardService)
	s.flowService = flow.New(s.devboardService, s.postureService)
	s.connectService = connect.New(s.coreService, s.vulnsService)
	s.vulnsService.Upstream = s
	s.planService.Upstream = s
	s.deployService.Upstream = s
	s.pipelineService.Upstream = s
	s.devboardService.Upstream = s
	s.gateService.Upstream = s
	return s
}
