package devsecops

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regexp"
	"regia/internal/engine"
	"strings"
)

var projectReference = regexp.MustCompile(`^[a-zA-Z0-9_]{1,32}-[0-9]{1,14}$`)

// La versione osservata vale soltanto per il servizio del repository associato.
// L'ambiente è facoltativo quando tutte le installazioni concordano sulla revisione.
func AnalysisRevision(ctx context.Context, tx pgx.Tx, repository, mode, value, environment string) (string, error) {
	if !engine.IsUUID(repository) {
		return "", nil
	}
	const service = `with linked as (
 select s.id,c.repository_role from services s join connector_repositories c on c.tenant_id=s.tenant_id
  and c.application_element_id=s.application_element_id and lower(c.full_name)=lower(s.repository)
  and c.service_name=s.name
 where c.id=$1 and c.mapping_status='confirmed' and s.archived_at is null and s.provider='github'
 )`
	var query string
	switch mode {
	case "release":
		query = service + ` select distinct lower(coalesce(r.commit,'')) from releases r join linked l on l.id=r.service_id
   left join environments e on e.id=r.environment_id
   where l.repository_role in ('application','library','infrastructure') and r.withdrawn_at is null and lower(r.version)=lower($2) and ($3='' or lower(e.name)=lower($3)) limit 2`
	case "project":
		if !projectReference.MatchString(value) {
			return "", nil
		}
		query = service + ` select distinct lower(b.commit) from branches b join linked l on l.id=b.service_id
   where b.state in ('open','draft') and (b.ref=$2 or lower(b.ref) ~ ('(^|[^a-z0-9])'||lower($2)||'([^a-z0-9]|$)'))
   and ($3='' or lower(b.environment)=lower($3)) limit 2`
	case "production", "vulnerability":
		running := envRunningSQL("d.service_id in (select id from linked where repository_role='application')")
		query = service + `, run as (` + running + `) select distinct lower(coalesce(r.commit,'')) from run
   left join releases r on r.id=run.release_id and r.service_id=run.service_id and r.version=run.version
   where ($3='' or lower(run.name)=lower($3))`
		if mode == "production" {
			query += ` and run.is_production and $2='' limit 2`
		} else {
			query += ` and exists(select from (` + envReportsSQL("d.service_id in (select id from linked where repository_role='application')") + `) er
    join vuln_report_findings l on l.report_id=er.report_id join findings f on f.id=l.finding_id
    where er.service_id=run.service_id and er.environment_id=run.environment_id
    and er.version=run.version and upper(f.cve)=upper($2)) limit 2`
		}
	default:
		return "", engine.ErrForbidden
	}
	// SQL testuale: la query cambia con la modalità (rilascio, progetto, produzione, vulnerabilità) e include i frammenti degli ambienti in esecuzione.
	rows, err := tx.Query(ctx, query, repository, strings.TrimSpace(value), strings.TrimSpace(environment))
	if err != nil {
		return "", err
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(candidates) != 1 {
		return "", err
	}
	return candidates[0], nil
}
