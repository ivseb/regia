package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/vulns"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService = core.Service
)

// Service gestisce i piani di rilascio e l'autorizzazione del cambio: finestre, blocchi e
// collegamento tra cambio e richiesta.
type Service struct {
	*coreService
	Upstream
}

// Upstream elenca i metodi che questo pacchetto chiama e che sono scritti in pacchetti che
// stanno sopra di lui: li fornisce il servizio del modulo, che si collega alla creazione.
// Ogni voce è una dipendenza all'indietro: toglierne una è un miglioramento.
type Upstream interface {
	Changes(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]vulns.ChangeRef, error)
	EnsureChange(ctx context.Context, tx pgx.Tx, actor engine.Actor, number, title string, aliases []string, st core.Settings) (string, string, error)
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service) *Service {
	return &Service{coreService: coreSvc}
}
