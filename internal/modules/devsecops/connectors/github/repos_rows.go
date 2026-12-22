package github

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/sqlval"
)

// repoRowOf porta una riga di connector_repositories nel repository della configurazione.
func repoRowOf(r githubsql.ListRepositoriesRow) repoRow {
	out := repoRow{Repository: Repository{Role: contract.RepositoryRole(r.RepositoryRole), DocumentationChecks: r.DocumentationChecks,
		ID: r.ID, ExternalID: r.ExternalID, FullName: r.FullName, Name: r.Name, DefaultBranch: r.DefaultBranch, HTMLURL: r.HtmlUrl,
		Description: r.Description, Archived: r.Archived, Private: r.Private, Missing: r.Missing, Status: r.MappingStatus,
		ServiceName: r.ServiceName, LastSyncedAt: r.LastSyncedAt, LastError: r.LastError, ConfirmedAt: r.ConfirmedAt}, cursors: r.Cursors}
	out.Versions = out.Role.Versions()
	if r.AppID != nil {
		out.Application = &AppRef{ID: *r.AppID, Key: sqlval.Deref(r.AppKey), Name: sqlval.Deref(r.AppName), Code: r.AppCode}
	}
	if r.SuggestedID != nil && out.Status == "suggested" {
		out.Suggestion = &SuggestionView{App: AppRef{ID: *r.SuggestedID, Key: sqlval.Deref(r.SuggestedKey), Name: sqlval.Deref(r.SuggestedName), Code: r.SuggestedCode},
			Reason: sqlval.Deref(r.SuggestionReason)}
		if r.SuggestionScore != nil {
			out.Suggestion.Score = float64(*r.SuggestionScore)
		}
	}
	return out
}

func orderedRepos(ctx context.Context, tx pgx.Tx, integrationID string) ([]repoRow, error) {
	rows, err := githubsql.New(tx).ListRepositories(ctx, integrationID)
	out := make([]repoRow, len(rows))
	for i, r := range rows {
		out[i] = repoRowOf(r)
	}
	return out, err
}

func liveRepos(ctx context.Context, tx pgx.Tx, integrationID string) ([]repoRow, error) {
	rows, err := githubsql.New(tx).ListLiveRepositories(ctx, integrationID)
	out := make([]repoRow, len(rows))
	for i, r := range rows {
		out[i] = repoRowOf(githubsql.ListRepositoriesRow(r))
	}
	return out, err
}

func confirmedRepos(ctx context.Context, tx pgx.Tx, integrationID string) ([]repoRow, error) {
	rows, err := githubsql.New(tx).ListConfirmedRepositories(ctx, integrationID)
	out := make([]repoRow, len(rows))
	for i, r := range rows {
		out[i] = repoRowOf(githubsql.ListRepositoriesRow(r))
	}
	return out, err
}

// lockedRepos legge e blocca il repository di un'integrazione: la lista è vuota se non esiste.
func lockedRepos(ctx context.Context, tx pgx.Tx, integrationID, repoID string) ([]repoRow, error) {
	rows, err := githubsql.New(tx).LockRepository(ctx, githubsql.LockRepositoryParams{IntegrationID: integrationID, ID: repoID})
	out := make([]repoRow, len(rows))
	for i, r := range rows {
		out[i] = repoRowOf(githubsql.ListRepositoriesRow(r))
	}
	return out, err
}

func repoByID(ctx context.Context, tx pgx.Tx, repoID string) ([]repoRow, error) {
	rows, err := githubsql.New(tx).RepositoryByID(ctx, repoID)
	out := make([]repoRow, len(rows))
	for i, r := range rows {
		out[i] = repoRowOf(githubsql.ListRepositoriesRow(r))
	}
	return out, err
}
