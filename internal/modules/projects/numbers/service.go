package numbers

import (
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/plan"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService  = core.Service
	gatesService = gates.Service
	planService  = plan.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*gatesService
	*planService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, gatesSvc *gates.Service, planSvc *plan.Service) *Service {
	return &Service{coreService: coreSvc, gatesService: gatesSvc, planService: planSvc}
}
