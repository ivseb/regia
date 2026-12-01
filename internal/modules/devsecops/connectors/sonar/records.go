package sonar

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/sonar/sonarapi"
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
	rows, err := tx.Query(ctx, `
		select r.id, q.project_key, r.name, q.branch, q.gate_status, q.conditions, q.bugs, q.vulnerabilities, q.hotspots, q.code_smells,
		  q.coverage::float8, q.duplications::float8, coalesce(q.reliability_rating, ''), coalesce(q.security_rating, ''),
		  coalesce(q.maintainability_rating, ''), coalesce(q.security_review_rating, ''), q.lines_of_code, q.analysis_at, q.read_at, q.url,
		  i.name, a.id, sa.key || '-' || a.number, a.title, coalesce(xa.code, '')
		from code_quality q
		join connector_repositories r on r.tenant_id = q.tenant_id and r.id = q.repository_id and r.mapping_status = 'confirmed'
		join integrations i on i.tenant_id = q.tenant_id and i.id = q.integration_id and i.active
		join elements a on a.tenant_id = r.tenant_id and a.id = r.application_element_id and a.deleted_at is null
		join spaces sa on sa.tenant_id = a.tenant_id and sa.id = a.space_id
		left join ext_application xa on xa.tenant_id = a.tenant_id and xa.element_id = a.id
		where ($1 = '' or r.application_element_id::text = $1) and ($2 = '' or q.integration_id::text = $2)
		order by case q.gate_status when 'error' then 0 when 'none' then 1 when 'warn' then 2 else 3 end, lower(r.name)
		limit $3`, f.ApplicationID, f.IntegrationID, f.Limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Quality, error) {
		var q Quality
		var conds []byte
		var app ghconn.AppRef
		err := row.Scan(&q.ProjectID, &q.Key, &q.Name, &q.Branch, &q.Gate, &conds, &q.Bugs, &q.Vulns, &q.Hotspots, &q.CodeSmells,
			&q.Coverage, &q.Duplication, &q.Ratings.Reliability, &q.Ratings.Security, &q.Ratings.Maintainability, &q.Ratings.SecurityReview,
			&q.Lines, &q.AnalysisAt, &q.ReadAt, &q.URL, &q.Integration, &app.ID, &app.Key, &app.Name, &app.Code)
		_ = json.Unmarshal(conds, &q.Conditions)
		if q.Conditions == nil {
			q.Conditions = []sonarapi.Condition{}
		}
		q.Application = &app
		return q, err
	})
	if out == nil {
		out = []Quality{}
	}
	return out, err
}
