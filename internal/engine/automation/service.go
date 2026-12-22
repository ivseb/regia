package automation

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/element"
	"regia/internal/engine/facts"
	"regia/internal/engine/visibility"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService       = core.Service
	visibilityService = visibility.Service
	factsService      = facts.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	*visibilityService
	*factsService
	Upstream
}

// Upstream elenca i metodi che questo pacchetto chiama e che sono scritti in pacchetti che
// stanno sopra di lui: li fornisce il servizio del modulo, che si collega alla creazione.
// Ogni voce è una dipendenza all'indietro: toglierne una è un miglioramento.
type Upstream interface {
	ApplyUpdate(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string, in UpdateInput, byRule bool) (*core.Element, error)
	Create(ctx context.Context, tx pgx.Tx, actor core.Actor, in element.CreateInput) (*core.Element, error)
	Transition(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID, to, comment string, o TransitionOpts) (*core.Element, error)
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, visibilitySvc *visibility.Service, factsSvc *facts.Service) *Service {
	return &Service{coreService: coreSvc, visibilityService: visibilitySvc, factsService: factsSvc}
}
