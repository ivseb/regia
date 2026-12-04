package contract

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// CommitLogIngestor conserva il registro dei commit di un servizio, tutti, anche quelli che non
// citano la chiave di un elemento (CommitIngestor tiene solo questi). Facoltativo: un Ingestor
// che non lo implementa non lo conserva. Idempotente. Restituisce quanti commit nuovi ha salvato.
type CommitLogIngestor interface {
	IngestCommitLog(ctx context.Context, tx pgx.Tx, actor engine.Actor, svc Service, commits []Commit) (int, error)
}
