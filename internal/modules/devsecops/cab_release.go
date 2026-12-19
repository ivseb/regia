package devsecops

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
)

// CABRelease confronta la stessa versione e lo stesso servizio nel medesimo
// ambiente. Un artefatto cambiato richiede nuove prove, anche a parità di tag.
type CABRelease struct {
	Tests            int                  `json:"tests"`
	Passed           int                  `json:"passed"`
	Acceptance       int                  `json:"acceptance"`
	Signed           int                  `json:"signed"`
	Attested         int                  `json:"attested"`
	ID               string               `json:"id"`
	Service          string               `json:"service"`
	Version          string               `json:"version"`
	Environment      string               `json:"environment"`
	Current          string               `json:"current"`
	Replaced         bool                 `json:"replaced"`
	Digest           string               `json:"digest"`
	Commit           string               `json:"commit"`
	Scope            string               `json:"scope"`
	Planned          bool                 `json:"planned"`
	Proofs           ArtifactProofSummary `json:"proofs"`
	serviceID, appID string
}

func (s *Service) CABReleases(ctx context.Context, tx pgx.Tx, a engine.Actor, changeID string) ([]CABRelease, error) {
	rows, err := tx.Query(ctx, `with versions as (
 select r.id,r.service_id,sv.name,sv.application_element_id,r.version,r.environment_id,coalesce(e.name,'') as env,
 coalesce(r.digest,'') as digest,coalesce(r.commit,'') as sha,r.payload_sha256 as content,false as planned
 from releases r join application_release_services sv on sv.tenant_id=r.tenant_id and sv.id=r.service_id
 left join environments e on e.tenant_id=r.tenant_id and e.id=r.environment_id
 where r.withdrawn_at is null and (r.change_id=$1 or exists(select 1 from release_changes rc where rc.release_id=r.id and rc.change_id=$1))
 union all
 select p.id,p.service_id,coalesce(sv.name,app.title,p.display_name,''),p.application_id,p.version,e.id,coalesce(p.environment,''),'','','',true
 from release_plans p left join application_release_services sv on sv.id=p.service_id and sv.tenant_id=p.tenant_id
 left join elements app on app.id=p.application_id and app.tenant_id=p.tenant_id
 left join environments e on e.tenant_id=p.tenant_id and lower(e.name)=lower(p.environment)
 where p.change_id=$1 and p.status='planned' and (p.service_id is null or sv.id is not null)
 )
 select v.id::text,coalesce(v.service_id::text,''),coalesce(v.application_element_id::text,''),v.name,v.version,v.env,v.digest,v.sha,v.planned,
 coalesce(cur.version,''),coalesce(cur.version<>v.version or (cur.digest<>'' and v.digest<>'' and cur.digest<>v.digest),false)
 and exists(select 1 from deployments_live d where d.environment_id=v.environment_id and d.service_id=v.service_id and d.version=v.version and d.status='succeeded'),
 encode(sha256(convert_to(coalesce(v.content,'')||coalesce((select string_agg(i.id::text||i.element_id::text,',' order by i.id)
 from release_manual_items i where (i.release_id=v.id or i.plan_id=v.id or i.plan_id in (select p.id from release_plans p where p.release_id=v.id)) and i.removed_at is null),'')
 ||coalesce((select string_agg(x.element_id::text||x.payload_hash,',' order by x.element_id) from release_attestations x where x.release_id=v.id),''),'UTF8')),'hex'),
 qa.tests,qa.passed,qa.acceptance,qa.signed,
 (select count(*) from release_attestations x where x.release_id=v.id and x.payload_hash=v.content)
 from versions v
 left join lateral (
  select count(i.id) filter(where i.status<>'na') as tests,count(i.id) filter(where i.status='passed') as passed,
    count(distinct s.id) filter(where s.acceptance_status<>'none') as acceptance,
    count(distinct s.id) filter(where s.acceptance_status='signed') as signed
  from changes c join test_sets s on s.tenant_id=c.tenant_id and (s.change_number=c.number or s.change_number=any(c.aliases))
  left join test_set_items i on i.tenant_id=s.tenant_id and i.test_set_id=s.id
  where c.id=$1 and s.application_element_id=v.application_element_id and s.release=v.version
   and test_origin_counts(s.origin,s.application_element_id) and not test_set_superseded(s.origin,s.source_key)
 ) qa on true
 left join lateral (select d.version,d.digest from deployments_live d
 where d.service_id=v.service_id and d.environment_id=v.environment_id and d.status='succeeded' order by d.started_at desc,d.id desc limit 1) cur on true
 order by v.name,v.version,v.env,v.id`, changeID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CABRelease, error) {
		var x CABRelease
		err := row.Scan(&x.ID, &x.serviceID, &x.appID, &x.Service, &x.Version, &x.Environment, &x.Digest, &x.Commit, &x.Planned, &x.Current, &x.Replaced, &x.Scope, &x.Tests, &x.Passed, &x.Acceptance, &x.Signed, &x.Attested)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	out := []CABRelease{}
	for _, x := range items {
		if x.appID != "" {
			ok, err := s.eng.CanRead(ctx, tx, a, x.appID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		if x.serviceID != "" && !x.Planned {
			if x.Proofs, err = s.ArtifactSummary(ctx, tx, x.serviceID, x.Version, x.Digest, x.Commit); err != nil {
				return nil, err
			}
		}
		out = append(out, x)
	}
	return out, nil
}
