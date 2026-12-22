package posture

import (
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/vulns"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService  = core.Service
	vulnsService = vulns.Service
)

// Service compone la sintesi della sicurezza e il dialogo con chi risponde delle applicazioni.
type Service struct {
	*coreService
	*vulnsService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, vulnsSvc *vulns.Service) *Service {
	return &Service{coreService: coreSvc, vulnsService: vulnsSvc}
}
