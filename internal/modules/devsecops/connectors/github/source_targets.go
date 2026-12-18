package github

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/platform/db"
	"strings"
)

// Il riferimento viene risolto dal server e rientra nell'impronta dell'anteprima.
type SourceTarget struct {
	Name        string `json:"name"`
	Repository  string `json:"repository,omitempty"`
	Application string `json:"application,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Revision    string `json:"revision,omitempty"`
	Commit      string `json:"commit,omitempty"`
}

type Targets map[string]SourceTarget

// I consensi del catalogo prevalgono sulle eccezioni configurate a mano.
// Non si ripiega su un indirizzo pubblico se un connettore smette di rispondere.
func AllowedSources(ctx context.Context, tx pgx.Tx, catalog bool) ([]string, Targets, error) {
	rows, err := tx.Query(ctx, `with available as (
 select r.*,count(*) over(partition by lower(r.full_name)) as copies
 from connector_repositories r join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
 where i.active and i.kind='github' and not r.archived and r.missing_since is null
 ), legacy as (
 select distinct x as name from discovery_config c, unnest(c.repositories) as x
 where not exists(select from application_sources a where lower(a.source)=lower(x))
 )
 select a.source,coalesce(a.repository_id::text,''),a.application_id::text,
 coalesce(nullif(a.branch,''),r.default_branch,''),a.revision::text
 from application_sources a join elements e on (e.tenant_id,e.id)=(a.tenant_id,a.application_id)
 join ext_application x on (x.tenant_id,x.element_id)=(a.tenant_id,a.application_id)
 left join available r on (r.tenant_id,r.id,r.application_element_id)=(a.tenant_id,a.repository_id,a.application_id)
 where $1 and a.enabled and e.deleted_at is null and x.joined_into is null and
 (a.repository_id is null or (r.copies=1 and r.mapping_status='confirmed' and r.full_name=a.source))
 union all select l.name,coalesce(r.id::text,''),'',coalesce(r.default_branch,''),''
 from legacy l left join available r on lower(l.name)=lower(r.full_name)
 where starts_with(l.name,'https://github.com/') or r.copies=1 order by 1`, catalog)
	if err != nil {
		return nil, nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Name, Repository, Application, Branch, Revision string }])
	if err != nil {
		return nil, nil, err
	}
	refs := Targets{}
	var names []string
	for _, v := range list {
		if _, ok := PublicDiscoveryRepo(v.Name); !ok && v.Repository == "" {
			continue
		}
		refs[v.Name] = SourceTarget{Name: v.Name, Repository: v.Repository, Application: v.Application, Branch: v.Branch, Revision: v.Revision}
		names = append(names, v.Name)
	}
	return names, refs, nil
}

func (s *Service) sourceClient(ctx context.Context, tenant string, target SourceTarget) (*Integration, secrets, error) {
	var it *Integration
	var sec secrets
	err := s.o.DB.InTenant(ctx, tenant, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var integration string
		err := tx.QueryRow(ctx, `select r.integration_id::text from connector_repositories r
   join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
   where i.active and i.kind='github' and r.id=$1 and lower(r.full_name)=lower($2)
   and r.missing_since is null and not r.archived`, target.Repository, target.Name).Scan(&integration)
		if err != nil {
			return err
		}
		it, sec, err = s.load(ctx, tx, integration)
		return err
	})
	return it, sec, err
}

func (t SourceTarget) Reference() string {
	if t.Commit != "" {
		return t.Commit
	}
	if strings.TrimSpace(t.Branch) == "" {
		return "HEAD"
	}
	return t.Branch
}
