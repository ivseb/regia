package incidents

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/risk/config"
	"regia/internal/modules/risk/core"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService   = core.Service
	configService = config.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*configService
	Upstream
}

// Upstream elenca i metodi che questo pacchetto chiama e che sono scritti in pacchetti che
// stanno sopra di lui: li fornisce il servizio del modulo, che si collega alla creazione.
// Ogni voce è una dipendenza all'indietro: toglierne una è un miglioramento.
type Upstream interface {
	AddDraftVersion(ctx context.Context, tx pgx.Tx, actor engine.Actor, n *Notification, fields []NoticeField, source string) (*DraftVersion, error)
	VoluntaryOptions(ctx context.Context, tx pgx.Tx, iv *IncidentView) ([]VoluntaryOption, error)
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, configSvc *config.Service) *Service {
	return &Service{coreService: coreSvc, configService: configSvc}
}
