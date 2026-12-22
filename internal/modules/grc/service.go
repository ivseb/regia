package grc

import (
	"regia/internal/modules/grc/audit"
	"regia/internal/modules/grc/catalog"
	"regia/internal/modules/grc/controls"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/coverage"
	"regia/internal/modules/grc/evidence"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService     = core.Service
	catalogService  = catalog.Service
	coverageService = coverage.Service
	evidenceService = evidence.Service
	controlsService = controls.Service
	auditService    = audit.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*catalogService
	*coverageService
	*evidenceService
	*controlsService
	*auditService
}

// newService crea i servizi dei sottopacchetti dal basso verso l'alto e li riunisce.
func newService() *Service {
	s := &Service{}
	s.coreService = &core.Service{}
	s.catalogService = catalog.New(s.coreService)
	s.coverageService = coverage.New(s.coreService, s.catalogService)
	s.evidenceService = evidence.New(s.coreService, s.coverageService)
	s.controlsService = controls.New(s.coreService, s.coverageService, s.evidenceService)
	s.auditService = audit.New(s.coreService, s.coverageService)
	s.catalogService.Upstream = s
	return s
}
