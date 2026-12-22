package gate

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/core"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService = core.Service
)

// Service valuta i cancelli di rilascio: politica, regole, evidenze verso la conformità e deroghe.
type Service struct {
	*coreService
	Upstream
}

// Upstream elenca i metodi che questo pacchetto chiama e che sono scritti in pacchetti che
// stanno sopra di lui: li fornisce il servizio del modulo, che si collega alla creazione.
// Ogni voce è una dipendenza all'indietro: toglierne una è un miglioramento.
type Upstream interface {
	RuleTests(ctx context.Context, tx pgx.Tx, g *GateCtx, r GateRule) ([]GateReason, error)
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service) *Service {
	return &Service{coreService: coreSvc}
}
