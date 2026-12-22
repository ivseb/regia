package board

import (
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/items"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService  = core.Service
	itemsService = items.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*itemsService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, itemsSvc *items.Service) *Service {
	return &Service{coreService: coreSvc, itemsService: itemsSvc}
}
