package devsecops

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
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
	if !actor.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	id, _, _, typ, err := elementRef(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	if typ != architecture.AppType {
		return nil, engine.InvalidCode("validation.devsecops.pipeline_ref_scope", "ref", "il pannello è di un asset logico o di un'applicazione")
	}
	out := &AppContext{Repositories: []ContextRepo{}, Services: []ContextService{}, Production: []ContextRunning{}}

	rows, err := tx.Query(ctx, `select r.full_name, r.html_url, r.description, r.default_branch, i.kind, r.archived, r.private, r.service_name, r.last_synced_at
		from connector_repositories r join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id
		where r.application_element_id = $1 and r.mapping_status = 'confirmed' and r.missing_since is null
		union all select a.source, a.source, '', '', 'github', false, false, '', null
		from application_sources a where a.application_id = $1 and a.repository_id is null
		order by 6, 1`, id)
	if err != nil {
		return nil, err
	}
	if out.Repositories, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ContextRepo]); err != nil {
		return nil, err
	}
	if out.Repositories == nil {
		out.Repositories = []ContextRepo{}
	}
	for i := range out.Repositories {
		if t := out.Repositories[i].LastSyncedAt; t != nil {
			u := t.UTC()
			out.Repositories[i].LastSyncedAt = &u
		}
	}

	rows, err = tx.Query(ctx, `select s.id::text, s.name, s.repository from application_release_services s where s.archived_at is null and s.application_element_id = $1 order by s.name`, id)
	if err != nil {
		return nil, err
	}
	if out.Services, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ContextService]); err != nil {
		return nil, err
	}
	if out.Services == nil {
		out.Services = []ContextService{}
	}
	if len(out.Services) > 0 {
		var rel ContextRelease
		err = tx.QueryRow(ctx, `select r.id::text, sv.name, r.version, coalesce(en.name, ''), coalesce(en.is_production, false), r.released_at
			from releases r join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
			left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
			where sv.archived_at is null and sv.application_element_id = $1 order by r.released_at desc, r.id limit 1`, id).
			Scan(&rel.ID, &rel.Service, &rel.Version, &rel.Environment, &rel.Production, &rel.At)
		switch {
		case err == nil:
			rel.At = rel.At.UTC()
			out.LastRelease = &rel
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
		prod, err := tx.Query(ctx, `with run as (`+envRunningSQL("d.service_id in (select id from application_release_services where archived_at is null and application_element_id = $1)")+`)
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

	err = tx.QueryRow(ctx, `select `+countSev("critical", "")+`, `+countSev("high", "")+` from findings f
		where f.application_element_id = $1 and f.category = 'vulnerability' and f.severity in ('critical', 'high') and f.status not in ('accepted', 'false_positive') and f.stage in `+openStages+findingNotArchived, id).
		Scan(&out.Vulns.Critical, &out.Vulns.High)
	return out, err
}
