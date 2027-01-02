package alm

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/alm/internal/almsql"
)

// TestSet è un test set letto, con i numeri per stato dei test pianificati.
type TestSet struct {
	ID          string     `json:"id"`
	Integration string     `json:"integration_id"`
	Project     string     `json:"project"`
	ExternalID  string     `json:"external_id"`
	Name        string     `json:"name"`
	Folder      string     `json:"folder"`
	Status      string     `json:"status"`
	Cycle       string     `json:"cycle"`
	Release     string     `json:"release"`
	Change      string     `json:"change"`
	Application *string    `json:"application"` // chiave dell'applicazione, se associata
	URL         string     `json:"url"`
	Counts      Counts     `json:"counts"`
	OpenDefects int        `json:"open_defects"`
	UpdatedAt   *time.Time `json:"updated_at"`
}

// Counts sono i test pianificati di un set, per stato attuale.
type Counts struct {
	Planned      int `json:"planned"`
	Passed       int `json:"passed"`
	Failed       int `json:"failed"`
	Blocked      int `json:"blocked"`
	NotCompleted int `json:"not_completed"`
	NoRun        int `json:"no_run"`
	NA           int `json:"na"`
}

// TestSetFilter filtra i test set letti.
type TestSetFilter struct {
	IntegrationID string
	Change        string // numero di change (o alias, risolto con la tabella changes)
	Limit         int
	Offset        int
}

// TestSets è una pagina dei test set letti da ALM, i più recenti prima, con quanti sono in tutto.
func TestSets(ctx context.Context, tx pgx.Tx, f TestSetFilter) ([]TestSet, int, error) {
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	params := almsql.TestSetsParams{MaxRows: int32(limit), RowOffset: int32(max(f.Offset, 0))}
	if f.IntegrationID != "" {
		if !validID(f.IntegrationID) {
			return []TestSet{}, 0, nil
		}
		params.IntegrationID = &f.IntegrationID
	}
	if n := strings.ToUpper(strings.TrimSpace(f.Change)); n != "" {
		params.Change = &n
	}
	q := almsql.New(tx)
	total, err := q.CountTestSets(ctx, almsql.CountTestSetsParams{IntegrationID: params.IntegrationID, Change: params.Change})
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.TestSets(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	out := make([]TestSet, len(rows))
	for i, r := range rows {
		out[i] = TestSet{ID: r.ID, Integration: r.IntegrationID, Project: r.Project, ExternalID: r.ExternalID, Name: r.Name, Folder: r.Folder,
			Status: r.Status, Cycle: r.Cycle, Release: r.Release, Change: r.ChangeNumber, Application: r.Ref, URL: r.Url,
			Counts: Counts{Planned: int(r.Planned), Passed: int(r.Passed), Failed: int(r.Failed), Blocked: int(r.Blocked),
				NotCompleted: int(r.NotCompleted), NoRun: int(r.NoRun), NA: int(r.Na)},
			OpenDefects: int(r.OpenDefects), UpdatedAt: r.SourceUpdatedAt}
	}
	return out, int(total), nil
}
