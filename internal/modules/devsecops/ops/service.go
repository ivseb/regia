package ops

import (
	"regia/internal/modules/devsecops/core"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService = core.Service
)

// Service avvia le operazioni sulle pipeline (rilancio, rinnovo, merge, rimozione di un ambiente) e
// ne mostra lo stato.
type Service struct {
	*coreService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service) *Service {
	return &Service{coreService: coreSvc}
}
