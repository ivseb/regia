package dashboard

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report/core"
)

// Due campi incorporati non possono chiamarsi entrambi Service: ogni servizio sottostante
// entra con un nome suo.
type (
	coreService = core.Service
)

// Service raccoglie le operazioni di questo pacchetto.
type Service struct {
	*coreService
	reasons ReadReasons
}

// Reasons dà un nome alle motivazioni delle richieste, che sceglie l'organizzazione.
type Reasons interface {
	Has(key string) bool
	Word(key string) string
	Label(key string) string
}

// ReadReasons legge le motivazioni dell'organizzazione; la passa chi compone il servizio.
type ReadReasons func(ctx context.Context, tx pgx.Tx) (Reasons, error)

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, reasons ReadReasons) *Service {
	return &Service{coreService: coreSvc, reasons: reasons}
}
