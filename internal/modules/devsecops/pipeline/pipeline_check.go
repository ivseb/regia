package pipeline

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/deploy"
	"regia/internal/modules/devsecops/internal/pipelinesql"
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

// CheckPipeline verifica nome, repository, applicazione ed eventuale coppia ambiente/versione di un
// servizio, rifiutando i nomi già usati con un'altra associazione. Con record scrive la ricevuta
// (chiamata col token della pipeline); senza, valida soltanto e non registra nulla.
func CheckPipeline(ctx context.Context, tx pgx.Tx, in contract.Service, environment, version string, record bool) (PipelineCheck, error) {
	out := PipelineCheck{Application: in.Application, Environment: environment, Version: version}
	if (environment == "") != (version == "") || len(environment) > 120 || len(version) > 120 || len(in.Application) > 120 {
		return out, engine.InvalidValue("version", "indica insieme ambiente e versione, massimo 120 caratteri")
	}
	if !pipelineServiceName.MatchString(in.Name) || len(in.Repository) > 300 || !pipelineRepository.MatchString(in.Repository) {
		return out, engine.InvalidValue("service", "indica un nome servizio e il percorso gruppo/repository")
	}
	app, err := deploy.AppByRef(ctx, tx, in.Application)
	if err != nil {
		return out, err
	}
	if in.Application != "" && app == "" {
		return out, engine.InvalidValue("application", "applicazione sconosciuta")
	}
	q := pipelinesql.New(tx)
	conflict, err := q.PipelineNameConflict(ctx, pipelinesql.PipelineNameConflictParams{Name: in.Name, Repository: in.Repository, Application: app})
	if err != nil {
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
	out.At, err = q.PipelineCheckRecord(ctx, pipelinesql.PipelineCheckRecordParams{Service: out.Name, Repository: out.Repository, Application: in.Application,
		Environment: environment, Version: version})
	return out, err
}

// RecentPipelineChecks elenca le ricevute di prova più recenti, per mostrare se la pipeline ha raggiunto Regia.
func RecentPipelineChecks(ctx context.Context, tx pgx.Tx) ([]PipelineCheck, error) {
	rows, err := pipelinesql.New(tx).PipelineChecksRecent(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PipelineCheck, len(rows))
	for i, r := range rows {
		out[i] = PipelineCheck{Application: r.Application, Environment: r.Environment, Version: r.Version, Name: r.Service, Repository: r.Repository, At: r.CheckedAt}
	}
	return out, nil
}
