package facts

import (
	"regia/internal/engine/core"
	"regia/internal/engine/fields"
	"regia/internal/engine/visibility"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService       = core.Service
	visibilityService = visibility.Service
	fieldsService     = fields.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*visibilityService
	*fieldsService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, visibilitySvc *visibility.Service, fieldsSvc *fields.Service) *Service {
	return &Service{coreService: coreSvc, visibilityService: visibilitySvc, fieldsService: fieldsSvc}
}
