package element

import (
	"regia/internal/engine/core"
	"regia/internal/engine/visibility"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService       = core.Service
	visibilityService = visibility.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*visibilityService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, visibilitySvc *visibility.Service) *Service {
	return &Service{coreService: coreSvc, visibilityService: visibilitySvc}
}
