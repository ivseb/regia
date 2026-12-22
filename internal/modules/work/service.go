package work

import (
	"regia/internal/modules/work/board"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/epic"
	"regia/internal/modules/work/items"
	"regia/internal/modules/work/sprint"
	"regia/internal/modules/work/teams"
	"regia/internal/modules/work/timesheet"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService      = core.Service
	teamsService     = teams.Service
	epicService      = epic.Service
	itemsService     = items.Service
	timesheetService = timesheet.Service
	boardService     = board.Service
	sprintService    = sprint.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*teamsService
	*epicService
	*itemsService
	*timesheetService
	*boardService
	*sprintService
}

// newService crea i servizi dei sottopacchetti dal basso verso l'alto e li riunisce.
func newService() *Service {
	s := &Service{}
	s.coreService = &core.Service{}
	s.teamsService = teams.New(s.coreService)
	s.epicService = epic.New(s.coreService)
	s.itemsService = items.New(s.coreService, s.teamsService)
	s.timesheetService = timesheet.New(s.coreService)
	s.boardService = board.New(s.coreService, s.itemsService)
	s.sprintService = sprint.New(s.coreService, s.itemsService, s.boardService)
	s.teamsService.Upstream = s
	return s
}
