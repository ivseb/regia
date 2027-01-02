package projects

import (
	"regia/internal/modules/projects/change"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/oversight"
	"regia/internal/modules/projects/part"
	"regia/internal/modules/projects/plan"
	"regia/internal/modules/projects/program"
	"regia/internal/modules/projects/supplier"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService      = core.Service
	gatesService     = gates.Service
	planService      = plan.Service
	numbersService   = numbers.Service
	supplierService  = supplier.Service
	partService      = part.Service
	changeService    = change.Service
	programService   = program.Service
	oversightService = oversight.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*gatesService
	*planService
	*numbersService
	*supplierService
	*partService
	*changeService
	*programService
	*oversightService
}

// newService crea i servizi dei sottopacchetti dal basso verso l'alto e li riunisce.
func newService() *Service {
	s := &Service{}
	s.coreService = &core.Service{}
	s.gatesService = gates.New(s.coreService)
	s.planService = plan.New(s.coreService, s.gatesService)
	s.numbersService = numbers.New(s.coreService, s.gatesService, s.planService)
	s.supplierService = supplier.New(s.coreService, s.planService)
	s.partService = part.New(s.coreService, s.planService, s.numbersService, s.supplierService)
	s.changeService = change.New(s.coreService, s.planService)
	s.programService = program.New(s.coreService, s.planService, s.numbersService, s.supplierService)
	s.oversightService = oversight.New(s.coreService, s.numbersService)
	s.gatesService.Upstream = s
	s.planService.Upstream = s
	return s
}
