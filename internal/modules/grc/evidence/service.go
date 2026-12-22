package evidence

import (
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService     = core.Service
	coverageService = coverage.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*coverageService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, coverageSvc *coverage.Service) *Service {
	return &Service{coreService: coreSvc, coverageService: coverageSvc}
}
