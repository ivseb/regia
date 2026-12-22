package items

import (
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/teams"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService  = core.Service
	teamsService = teams.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*teamsService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, teamsSvc *teams.Service) *Service {
	return &Service{coreService: coreSvc, teamsService: teamsSvc}
}
