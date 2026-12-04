package devsecops

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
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
	var serviceID string
	if err := tx.QueryRow(ctx, "select id::text from services where lower(name) = lower($1)", name).Scan(&serviceID); err != nil {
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
		tag, err := tx.Exec(ctx, `insert into service_commits (tenant_id, id, service_id, sha, title, author, committed_at, url)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7) on conflict (tenant_id, service_id, sha) do nothing`,
			db.NewID(), serviceID, clip(sha, 64), contract.CommitTitle(c.Message, maxCommitTitle), clip(c.Author, maxCommitAuthor),
			c.At.UTC(), clip(cleanURL(c.URL), 500))
		if err != nil {
			return n, err
		}
		n += int(tag.RowsAffected())
	}
	return n, nil
}
