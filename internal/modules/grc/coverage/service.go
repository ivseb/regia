package coverage

import (
	"regia/internal/modules/grc/catalog"
	"regia/internal/modules/grc/core"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService    = core.Service
	catalogService = catalog.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*catalogService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, catalogSvc *catalog.Service) *Service {
	return &Service{coreService: coreSvc, catalogService: catalogSvc}
}
