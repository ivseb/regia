package process

import (
	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/facts"
	"regia/internal/engine/visibility"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService       = core.Service
	visibilityService = visibility.Service
	factsService      = facts.Service
	automationService = automation.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*visibilityService
	*factsService
	*automationService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, visibilitySvc *visibility.Service, factsSvc *facts.Service, automationSvc *automation.Service) *Service {
	return &Service{coreService: coreSvc, visibilityService: visibilitySvc, factsService: factsSvc, automationService: automationSvc}
}
