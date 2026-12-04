package github

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
)

// ingestCommitLog consegna il registro di tutti i commit letti (anche senza chiave), se
// l'Ingestor lo conserva: i rilasci mostrano così cosa contengono.
func ingestCommitLog(ctx context.Context, tx pgx.Tx, ing contract.Ingestor, act engine.Actor, svc contract.Service, commits []contract.Commit) error {
	if cl, ok := ing.(contract.CommitLogIngestor); ok && len(commits) > 0 {
		_, err := cl.IngestCommitLog(ctx, tx, act, svc, commits)
		return err
	}
	return nil
}
