package github

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/platform/sqlval"
)

// adoptionRepoByID legge un repository proponibile con il nome del suo servizio.
func adoptionRepoByID(ctx context.Context, tx pgx.Tx, id string) (*AdoptionRepo, string, error) {
	row, err := githubsql.New(tx).AdoptionRepository(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrRepoNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return &AdoptionRepo{ID: row.ID, IntegrationID: row.IntegrationID, FullName: row.FullName, DefaultBranch: row.DefaultBranch,
		Mapped: row.Mapped, Suggested: row.Suggested, Archived: row.Archived}, row.ServiceName, nil
}

// adoptionRecord è ciò che si salva di una pull request appena aperta, oltre ai dati già in prepared.
type adoptionRecord struct {
	branch, title string
	files         []byte
	changed       int
}

// recordAdoption salva la pull request aperta, lascia la traccia nel registro e rilegge la riga.
func recordAdoption(ctx context.Context, tx pgx.Tx, a Actor, p *prepared, pr *ghapi.Pull, rec adoptionRecord) (*AdoptionPR, error) {
	number, err := sqlval.Int32(pr.Number)
	if err != nil {
		return nil, err
	}
	version := int32(p.pol.Version)
	id, err := githubsql.New(tx).InsertAdoption(ctx, githubsql.InsertAdoptionParams{ApplicationElementID: &p.appUUID, IntegrationID: &p.it.ID,
		Repository: p.pv.Repository, BaseBranch: p.pv.DefaultBranch, Branch: rec.branch, PrNumber: number, PrUrl: pr.HTMLURL, Title: rec.title,
		PolicyVersion: &version, ClassKey: &p.pol.ClassKey, Files: rec.files, CreatedBy: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := audited(ctx, tx, a, "devsecops.adoption.pr", "pipeline_adoption", id, adoptionPRAudit{Repository: p.pv.Repository, PullRequest: pr.Number,
		Application: p.pol.AppKey, PolicyVersion: p.pol.Version, Files: rec.changed}); err != nil {
		return nil, err
	}
	list, err := adoptionByID(ctx, tx, id)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

func adoptionsByApplication(ctx context.Context, tx pgx.Tx, appID string) ([]AdoptionPR, error) {
	rows, err := githubsql.New(tx).AdoptionsByApplication(ctx, &appID)
	if err != nil {
		return nil, err
	}
	out := make([]AdoptionPR, len(rows))
	for i, r := range rows {
		out[i] = adoptionOf(githubsql.AdoptionByIDRow(r))
	}
	return out, nil
}

func adoptionsByApplications(ctx context.Context, tx pgx.Tx, appIDs []string) ([]AdoptionPR, error) {
	rows, err := githubsql.New(tx).AdoptionsByApplications(ctx, appIDs)
	if err != nil {
		return nil, err
	}
	out := make([]AdoptionPR, len(rows))
	for i, r := range rows {
		out[i] = adoptionOf(githubsql.AdoptionByIDRow(r))
	}
	return out, nil
}

func adoptionByID(ctx context.Context, tx pgx.Tx, id string) ([]AdoptionPR, error) {
	rows, err := githubsql.New(tx).AdoptionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]AdoptionPR, len(rows))
	for i, r := range rows {
		out[i] = adoptionOf(r)
	}
	return out, nil
}

func adoptionOf(r githubsql.AdoptionByIDRow) AdoptionPR {
	p := AdoptionPR{ID: r.ID, ApplicationID: r.ApplicationElementID, IntegrationID: r.IntegrationID, Repository: r.Repository, BaseBranch: r.BaseBranch,
		Branch: r.Branch, Number: int(r.PrNumber), URL: r.PrUrl, Title: r.Title, State: r.State, Class: r.ClassKey, Files: []AdoptedFile{},
		LastError: r.LastError, CreatedAt: r.CreatedAt, SyncedAt: r.SyncedAt, ClosedAt: r.ClosedAt}
	if r.PolicyVersion != nil {
		v := int(*r.PolicyVersion)
		p.PolicyVersion = &v
	}
	_ = json.Unmarshal(r.Files, &p.Files)
	return p
}
