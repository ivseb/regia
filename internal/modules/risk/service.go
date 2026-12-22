package risk

import (
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/notices"
	"regia/internal/modules/risk/overview"
	"regia/internal/modules/risk/providers"
	"regia/internal/modules/risk/risks"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService      = core.Service
	providersService = providers.Service
	configService    = config.Service
	incidentsService = incidents.Service
	noticesService   = notices.Service
	risksService     = risks.Service
	overviewService  = overview.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*providersService
	*configService
	*incidentsService
	*noticesService
	*risksService
	*overviewService
}

// newService crea i servizi dei sottopacchetti dal basso verso l'alto e li riunisce.
func newService() *Service {
	s := &Service{}
	s.coreService = &core.Service{}
	s.providersService = providers.New(s.coreService)
	s.configService = config.New(s.coreService)
	s.incidentsService = incidents.New(s.coreService, s.configService)
	s.noticesService = notices.New(s.coreService, s.providersService, s.configService, s.incidentsService)
	s.risksService = risks.New(s.coreService, s.configService)
	s.overviewService = overview.New(s.coreService, s.providersService, s.configService, s.incidentsService, s.risksService)
	s.incidentsService.Upstream = s
	return s
}
