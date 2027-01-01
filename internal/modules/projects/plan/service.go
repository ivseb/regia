package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService  = core.Service
	gatesService = gates.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*gatesService
	Upstream
}

// Upstream elenca i metodi che questo pacchetto chiama e che sono scritti in pacchetti che
// stanno sopra di lui: li fornisce il servizio del modulo, che si collega alla creazione.
// Ogni voce è una dipendenza all'indietro: toglierne una è un miglioramento.
type Upstream interface {
	CheckTolerances(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error
	AskRemoval(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, projectID string) (string, error)
	NotifyDeps(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, gatesSvc *gates.Service) *Service {
	return &Service{coreService: coreSvc, gatesService: gatesSvc}
}
