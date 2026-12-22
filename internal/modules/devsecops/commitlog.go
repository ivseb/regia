package devsecops

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/platform/db"
)

var _ contract.CommitLogIngestor = (*Service)(nil)

// IngestCommitLog salva nel registro del servizio i commit letti (titolo, autore, data, link).
// Idempotente: lo stesso sha si registra una volta.
func (s *Service) IngestCommitLog(ctx context.Context, tx pgx.Tx, actor engine.Actor, svc contract.Service, commits []contract.Commit) (int, error) {
	if len(commits) == 0 {
		return 0, nil
	}
	name := clip(svc.Name, 200)
	if name == "" {
		name = clip(svc.Repository, 200)
	}
	q := pipelinesql.New(tx)
	serviceID, err := q.ServiceIDByName(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	n := 0
	for _, c := range commits {
		sha := strings.ToLower(strings.TrimSpace(c.SHA))
		if sha == "" || c.At.IsZero() {
			continue
		}
		added, err := q.ServiceCommitAdd(ctx, pipelinesql.ServiceCommitAddParams{ID: db.NewID(), ServiceID: serviceID, Sha: clip(sha, 64),
			Title: contract.CommitTitle(c.Message, maxCommitTitle), Author: clip(c.Author, maxCommitAuthor), CommittedAt: c.At.UTC(), Url: clip(cleanURL(c.URL), 500)})
		if err != nil {
			return n, err
		}
		n += int(added)
	}
	return n, nil
}
