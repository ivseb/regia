package program

import (
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/plan"
	"regia/internal/modules/projects/supplier"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService     = core.Service
	planService     = plan.Service
	numbersService  = numbers.Service
	supplierService = supplier.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*planService
	*numbersService
	*supplierService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, planSvc *plan.Service, numbersSvc *numbers.Service, supplierSvc *supplier.Service) *Service {
	return &Service{coreService: coreSvc, planService: planSvc, numbersService: numbersSvc, supplierService: supplierSvc}
}
