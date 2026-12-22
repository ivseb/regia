package deploy

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/vulns"
)

// Contesto di un'applicazione: ciò che Regia già sa e che chi apre la scheda vuole vedere insieme.
// Solo dati esistenti, nessun campo da compilare a mano: i repository collegati dai connettori
// (nome, link, descrizione, ramo predefinito), i servizi, l'ultimo rilascio, cosa gira in
// produzione e le vulnerabilità critiche e alte ancora aperte. Team, criticità e classificazione
// dei dati sono già nella scheda dell'applicazione (ext_application) e li legge il frontend da lì.

// ContextRepo è un repository collegato all'applicazione.
type ContextRepo struct {
	FullName      string     `json:"full_name"`
	URL           string     `json:"url"`
	Description   string     `json:"description"`
	DefaultBranch string     `json:"default_branch"`
	Provider      string     `json:"provider"` // github | gitea
	Archived      bool       `json:"archived"`
	Private       bool       `json:"private"`
	Service       string     `json:"service"`
	LastSyncedAt  *time.Time `json:"last_synced_at"`
}

// ContextService è un servizio dell'applicazione.
type ContextService struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Repository *string `json:"repository"`
}

// ContextRelease è l'ultimo rilascio di un servizio dell'applicazione.
type ContextRelease struct {
	ID          string    `json:"id"`
	Service     string    `json:"service"`
	Version     string    `json:"version"`
	Environment string    `json:"environment"`
	Production  bool      `json:"production"`
	At          time.Time `json:"at"`
}

// ContextRunning è una versione che gira in un ambiente di produzione.
type ContextRunning struct {
	Service     string    `json:"service"`
	Environment string    `json:"environment"`
	Version     string    `json:"version"`
	Since       time.Time `json:"since"`
}

// ContextVulns sono le vulnerabilità critiche e alte ancora da decidere dell'applicazione.
type ContextVulns struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
}

// AppContext è la risposta di GET /api/v1/devsecops/elements/{ref}/context.
type AppContext struct {
	Repositories []ContextRepo    `json:"repositories"`
	Services     []ContextService `json:"services"`
	LastRelease  *ContextRelease  `json:"last_release"`
	Production   []ContextRunning `json:"production"`
	Vulns        ContextVulns     `json:"vulns"`
}

// ApplicationContext raccoglie il contesto dell'applicazione indicata (chiave o id).
func (s *Service) ApplicationContext(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*AppContext, error) {
	if !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	id, _, _, typ, err := vulns.ElementRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if typ != architecture.AppType {
		return nil, engine.InvalidCode("validation.devsecops.pipeline_ref_scope", "ref", "il pannello è di un asset logico o di un'applicazione")
	}
	out := &AppContext{Repositories: []ContextRepo{}, Services: []ContextService{}, Production: []ContextRunning{}}

	repos, err := deploysql.New(tx).ContextRepositories(ctx, &id)
	if err != nil {
		return nil, err
	}
	out.Repositories = make([]ContextRepo, len(repos))
	for i, r := range repos {
		out.Repositories[i] = ContextRepo{FullName: r.FullName, URL: r.Url, Description: r.Description, DefaultBranch: r.DefaultBranch,
			Provider: r.Provider, Archived: r.Archived, Private: r.Private, Service: r.Service, LastSyncedAt: r.LastSyncedAt}
	}
	for i := range out.Repositories {
		if t := out.Repositories[i].LastSyncedAt; t != nil {
			u := t.UTC()
			out.Repositories[i].LastSyncedAt = &u
		}
	}

	services, err := deploysql.New(tx).ContextServices(ctx, &id)
	if err != nil {
		return nil, err
	}
	out.Services = make([]ContextService, len(services))
	for i, sv := range services {
		out.Services[i] = ContextService(sv)
	}
	if len(out.Services) > 0 {
		last, err := deploysql.New(tx).ContextLastRelease(ctx, &id)
		switch {
		case err == nil:
			rel := ContextRelease(last)
			rel.At = rel.At.UTC()
			out.LastRelease = &rel
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
		// Testuale: la sottoquery dei deploy in corso è un frammento condiviso (envRunningSQL).
		prod, err := tx.Query(ctx, `with run as (`+vulns.EnvRunningSQL("d.service_id in (select id from application_release_services where archived_at is null and application_element_id = $1)")+`)
			select sv.name, run.name, run.version, run.started_at from run
			join application_release_services sv on sv.id = run.service_id where run.is_production
			order by run.ordinal, sv.name`, id)
		if err != nil {
			return nil, err
		}
		if out.Production, err = pgx.CollectRows(prod, pgx.RowToStructByPos[ContextRunning]); err != nil {
			return nil, err
		}
		if out.Production == nil {
			out.Production = []ContextRunning{}
		}
		for i := range out.Production {
			out.Production[i].Since = out.Production[i].Since.UTC()
		}
	}

	// Testuale: i conteggi per gravità e le fasi aperte sono frammenti condivisi (countSev, openStages).
	err = tx.QueryRow(ctx, `select `+vulns.CountSev("critical", "")+`, `+vulns.CountSev("high", "")+` from findings f
		where f.application_element_id = $1 and f.category = 'vulnerability' and f.severity in ('critical', 'high') and f.status not in ('accepted', 'false_positive') and f.stage in `+vulns.OpenStages+vulns.FindingNotArchived, id).
		Scan(&out.Vulns.Critical, &out.Vulns.High)
	return out, err
}
