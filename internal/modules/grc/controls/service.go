package controls

import (
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/grc/evidence"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService     = core.Service
	coverageService = coverage.Service
	evidenceService = evidence.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*coverageService
	*evidenceService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, coverageSvc *coverage.Service, evidenceSvc *evidence.Service) *Service {
	return &Service{coreService: coreSvc, coverageService: coverageSvc, evidenceService: evidenceSvc}
}
