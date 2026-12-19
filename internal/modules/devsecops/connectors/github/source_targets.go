package github

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
	"strings"
)

// Il riferimento viene risolto dal server e rientra nell'impronta dell'anteprima.
type SourceTarget struct {
	Role               contract.RepositoryRole `json:"role,omitempty"`
	ApplicationVersion bool                    `json:"application_version"`
	Versions           bool                    `json:"versions"`
	Ref                string                  `json:"catalog_application,omitempty"`
	Name               string                  `json:"name"`
	Repository         string                  `json:"repository,omitempty"`
	Application        string                  `json:"application,omitempty"`
	Branch             string                  `json:"branch,omitempty"`
	Revision           string                  `json:"revision,omitempty"`
	Commit             string                  `json:"commit,omitempty"`
}

type Targets map[string]SourceTarget

// I consensi del catalogo prevalgono sulle eccezioni configurate a mano.
// Non si ripiega su un indirizzo pubblico se un connettore smette di rispondere.
func AllowedSources(ctx context.Context, tx pgx.Tx, catalog bool, eng *engine.Service, actor engine.Actor) ([]string, Targets, error) {
	rows, err := tx.Query(ctx, `with available as (
 select r.*,count(*) over(partition by lower(r.full_name)) as copies
 from connector_repositories r join integrations i on (i.tenant_id,i.id)=(r.tenant_id,r.integration_id)
 where i.active and i.kind='github' and not r.archived and r.missing_since is null
 ), legacy as (
 select distinct x as name from discovery_config c, unnest(c.repositories) as x
 where $2 and not exists(select from application_sources a where lower(a.source)=lower(x))
 )
 select a.source,coalesce(a.repository_id::text,''),a.application_id::text,
 coalesce(nullif(a.branch,''),r.default_branch,''),a.revision::text,e.ref,coalesce(r.repository_role,'')
 from application_sources a join elements e on (e.tenant_id,e.id)=(a.tenant_id,a.application_id)
 join ext_application x on (x.tenant_id,x.element_id)=(a.tenant_id,a.application_id)
 left join available r on (r.tenant_id,r.id,r.application_element_id)=(a.tenant_id,a.repository_id,a.application_id)
 where $1 and a.enabled and ($2 or exists(
  select from application_source_readers sr where sr.source=a.source
  and (sr.member_id=$3 or sr.group_id in (select member_groups($3))))) and e.deleted_at is null and x.joined_into is null and
 (a.repository_id is null or (r.copies=1 and r.mapping_status='confirmed' and r.full_name=a.source))
 union all select l.name,coalesce(r.id::text,''),'',coalesce(r.default_branch,''),'','',coalesce(r.repository_role,'')
 from legacy l left join available r on lower(l.name)=lower(r.full_name)
 where starts_with(l.name,'https://github.com/') or r.copies=1 order by 1`, catalog, actor.Has("tenant.admin"), actor.MemberID)
	if err != nil {
		return nil, nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		Name, Repository, Application, Branch, Revision, Ref string
		Role                                                 contract.RepositoryRole
	}])
	if err != nil {
		return nil, nil, err
	}
	visible := map[string]bool{}
	if !actor.Has("tenant.admin") {
		ids := make([]string, 0, len(list))
		for _, v := range list {
			ids = append(ids, v.Application)
		}
		found, x := eng.VisibleElementIDs(ctx, tx, actor, ids)
		if x != nil {
			return nil, nil, x
		}
		for _, id := range found {
			visible[id] = true
		}
	}
	refs := Targets{}
	var names []string
	for _, v := range list {
		if !actor.Has("tenant.admin") && !visible[v.Application] {
			continue
		}
		if _, ok := PublicDiscoveryRepo(v.Name); !ok && v.Repository == "" {
			continue
		}
		refs[v.Name] = SourceTarget{Role: v.Role, ApplicationVersion: v.Repository != "" && v.Role.Application(), Versions: v.Repository != "" && v.Role.Versions(), Ref: v.Ref, Name: v.Name, Repository: v.Repository, Application: v.Application, Branch: v.Branch, Revision: v.Revision}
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
