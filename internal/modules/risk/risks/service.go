package risks

import (
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService   = core.Service
	configService = config.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*configService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, configSvc *config.Service) *Service {
	return &Service{coreService: coreSvc, configService: configSvc}
}
