package devsecops

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
)

// La ricevuta di prova non censisce un servizio e non cambia le osservazioni di sicurezza.
type PipelineCheck struct {
	Application string    `json:"application"`
	Environment string    `json:"environment"`
	Version     string    `json:"version"`
	Name        string    `json:"name"`
	Repository  string    `json:"repository"`
	At          time.Time `json:"checked_at"`
}

var pipelineServiceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,199}$`)
var pipelineRepository = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+$`)

func CheckPipeline(ctx context.Context, tx pgx.Tx, in contract.Service, environment, version string, record bool) (PipelineCheck, error) {
	out := PipelineCheck{Application: in.Application, Environment: environment, Version: version}
	if (environment == "") != (version == "") || len(environment) > 120 || len(version) > 120 || len(in.Application) > 120 {
		return out, engine.InvalidValue("version", "indica insieme ambiente e versione, massimo 120 caratteri")
	}
	if !pipelineServiceName.MatchString(in.Name) || len(in.Repository) > 300 || !pipelineRepository.MatchString(in.Repository) {
		return out, engine.InvalidValue("service", "indica un nome servizio e il percorso gruppo/repository")
	}
	app, err := appByRef(ctx, tx, in.Application)
	if err != nil {
		return out, err
	}
	if in.Application != "" && app == "" {
		return out, engine.InvalidValue("application", "applicazione sconosciuta")
	}
	var conflict bool
	if err := tx.QueryRow(ctx, `select exists(select 1 from services where lower(name)=lower($1)
   and (archived_at is not null or (coalesce(repository,'')<>'' and lower(repository)<>lower($2))
   or ($3<>'' and application_element_id is not null and application_element_id::text<>$3)))`, in.Name, in.Repository, app).Scan(&conflict); err != nil {
		return out, err
	}
	if conflict {
		return out, engine.InvalidValue("service", "nome già in uso con un'altra associazione o archiviato")
	}
	// La sessione amministrativa può validare i parametri. Solo il token della pipeline prova la ricezione.
	if !record {
		return out, nil
	}
	out.Name = strings.ToLower(in.Name)
	out.Repository = in.Repository
	err = tx.QueryRow(ctx, `insert into pipeline_checks (tenant_id,service,repository,application,environment,version)
  values(app_tenant(),$1,$2,$3,$4,$5) on conflict (tenant_id,service) do update
  set checked_at=now(), repository=excluded.repository,application=excluded.application,environment=excluded.environment,version=excluded.version returning checked_at`, out.Name, out.Repository, in.Application, environment, version).Scan(&out.At)
	return out, err
}

func RecentPipelineChecks(ctx context.Context, tx pgx.Tx) ([]PipelineCheck, error) {
	rows, err := tx.Query(ctx, `select application,environment,version,service,repository,checked_at from pipeline_checks order by checked_at desc,service limit 100`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PipelineCheck])
}
