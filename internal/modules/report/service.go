package report

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report/charts"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/dashboard"
	"regia/internal/modules/report/indicators"
	"regia/internal/modules/report/portal"
	"regia/internal/modules/report/status"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService       = core.Service
	statusService     = status.Service
	indicatorsService = indicators.Service
	dashboardService  = dashboard.Service
	portalService     = portal.Service
	chartsService     = charts.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*statusService
	*indicatorsService
	*dashboardService
	*portalService
	*chartsService
}

// newService crea i servizi dei sottopacchetti dal basso verso l'alto e li riunisce.
func newService() *Service {
	s := &Service{}
	s.coreService = &core.Service{}
	s.statusService = status.New(s.coreService)
	s.indicatorsService = indicators.New(s.coreService)
	s.dashboardService = dashboard.New(s.coreService, func(ctx context.Context, tx pgx.Tx) (dashboard.Reasons, error) { return portal.Reasons(ctx, tx) })
	s.portalService = portal.New(s.coreService)
	s.chartsService = charts.New(s.coreService)
	return s
}
