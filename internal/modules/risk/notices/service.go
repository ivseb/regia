package notices

import (
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
	"regia/internal/modules/risk/incidents"
	"regia/internal/modules/risk/providers"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService      = core.Service
	providersService = providers.Service
	configService    = config.Service
	incidentsService = incidents.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*providersService
	*configService
	*incidentsService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, providersSvc *providers.Service, configSvc *config.Service, incidentsSvc *incidents.Service) *Service {
	return &Service{coreService: coreSvc, providersService: providersSvc, configService: configSvc, incidentsService: incidentsSvc}
}
