package sonar

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/sonar/internal/sonarsql"
	"regia/internal/modules/devsecops/connectors/sonar/sonarapi"
	"regia/internal/platform/sqlval"
)

// Quality è l'ultima lettura di un progetto Sonar associato a un'applicazione: il riquadro
// «Qualità del codice» della scheda dell'applicazione.
type Quality struct {
	ProjectID   string               `json:"project_id"`
	Key         string               `json:"key"`
	Name        string               `json:"name"`
	Branch      string               `json:"branch"` // "" = principale
	Gate        string               `json:"gate"`   // ok | warn | error | none
	Conditions  []sonarapi.Condition `json:"conditions"`
	Bugs        *int                 `json:"bugs"`
	Vulns       *int                 `json:"vulnerabilities"`
	Hotspots    *int                 `json:"hotspots"`
	CodeSmells  *int                 `json:"code_smells"`
	Coverage    *float64             `json:"coverage"`
	Duplication *float64             `json:"duplications"`
	Ratings     Ratings              `json:"ratings"`
	Lines       *int                 `json:"lines_of_code"`
	AnalysisAt  *time.Time           `json:"analysis_at"`
	ReadAt      time.Time            `json:"read_at"`
	URL         string               `json:"url"`
	Integration string               `json:"integration"`
	Application *ghconn.AppRef       `json:"application"`
}

// Ratings sono i rating da A a E ("" se Sonar non li dà).
type Ratings struct {
	Reliability     string `json:"reliability"`
	Security        string `json:"security"`
	Maintainability string `json:"maintainability"`
	SecurityReview  string `json:"security_review"`
}

// QualityFilter filtra le letture.
type QualityFilter struct {
	ApplicationID string // id dell'elemento applicazione
	IntegrationID string
	Limit         int
}

// Qualities elenca le letture dei progetti associati (stato del gate peggiore prima).
func Qualities(ctx context.Context, tx pgx.Tx, f QualityFilter) ([]Quality, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	if (f.ApplicationID != "" && !validID(f.ApplicationID)) || (f.IntegrationID != "" && !validID(f.IntegrationID)) {
		return []Quality{}, nil
	}
	rows, err := sonarsql.New(tx).Qualities(ctx, sonarsql.QualitiesParams{ApplicationID: f.ApplicationID, IntegrationID: f.IntegrationID, RowLimit: int32(f.Limit)})
	if err != nil {
		return nil, err
	}
	out := make([]Quality, 0, len(rows))
	for _, r := range rows {
		out = append(out, qualityFromRow(r))
	}
	return out, nil
}

// qualityFromRow compone la lettura dalla riga; le condizioni illeggibili restano una lista vuota.
func qualityFromRow(r sonarsql.QualitiesRow) Quality {
	q := Quality{ProjectID: r.ProjectID, Key: r.ProjectKey, Name: r.Name, Branch: r.Branch, Gate: r.GateStatus,
		Bugs: r.Bugs, Vulns: r.Vulnerabilities, Hotspots: r.Hotspots, CodeSmells: r.CodeSmells,
		Coverage: r.Coverage, Duplication: r.Duplications,
		Ratings: Ratings{Reliability: r.ReliabilityRating, Security: r.SecurityRating, Maintainability: r.MaintainabilityRating, SecurityReview: r.SecurityReviewRating},
		Lines:   r.LinesOfCode, AnalysisAt: r.AnalysisAt, ReadAt: r.ReadAt, URL: r.Url, Integration: r.IntegrationName,
		Application: &ghconn.AppRef{ID: r.AppID, Key: sqlval.Deref(r.AppKey), Name: r.AppName, Code: r.AppCode}}
	_ = json.Unmarshal(r.Conditions, &q.Conditions)
	if q.Conditions == nil {
		q.Conditions = []sonarapi.Condition{}
	}
	return q
}
