package indicators

import (
	"regia/internal/modules/report/core"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService = core.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service) *Service {
	return &Service{coreService: coreSvc}
}
