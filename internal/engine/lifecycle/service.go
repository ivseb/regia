package lifecycle

import (
	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/facts"
	"regia/internal/engine/fields"
	"regia/internal/engine/process"
	"regia/internal/engine/visibility"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService       = core.Service
	visibilityService = visibility.Service
	fieldsService     = fields.Service
	factsService      = facts.Service
	elementService    = element.Service
	automationService = automation.Service
	processService    = process.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*visibilityService
	*fieldsService
	*factsService
	*elementService
	*automationService
	*processService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, visibilitySvc *visibility.Service, fieldsSvc *fields.Service, factsSvc *facts.Service, elementSvc *element.Service, automationSvc *automation.Service, processSvc *process.Service) *Service {
	return &Service{coreService: coreSvc, visibilityService: visibilitySvc, fieldsService: fieldsSvc, factsService: factsSvc, elementService: elementSvc, automationService: automationSvc, processService: processSvc}
}
