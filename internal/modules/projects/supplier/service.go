package supplier

import (
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/plan"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService = core.Service
	planService = plan.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*planService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, planSvc *plan.Service) *Service {
	return &Service{coreService: coreSvc, planService: planSvc}
}
