-- name: CabReleases :many
with versions as (
 select r.id,r.service_id,sv.name,sv.application_element_id,r.version,r.environment_id,coalesce(e.name,'') as env,
 coalesce(r.digest,'') as digest,coalesce(r.commit,'') as sha,r.payload_sha256 as content,false as planned
 from releases r join application_release_services sv on sv.tenant_id=r.tenant_id and sv.id=r.service_id
 left join environments e on e.tenant_id=r.tenant_id and e.id=r.environment_id
 where r.withdrawn_at is null and (r.change_id=sqlc.arg(change_id)::uuid or exists(select 1 from release_changes rc where rc.release_id=r.id and rc.change_id=sqlc.arg(change_id)::uuid))
 union all
 select p.id,p.service_id,coalesce(sv.name,app.title,p.display_name,''),p.application_id,p.version,e.id,coalesce(p.environment,''),'','','',true
 from release_plans p left join application_release_services sv on sv.id=p.service_id and sv.tenant_id=p.tenant_id
 left join elements app on app.id=p.application_id and app.tenant_id=p.tenant_id
 left join environments e on e.tenant_id=p.tenant_id and lower(e.name)=lower(p.environment)
 where p.change_id=sqlc.arg(change_id)::uuid and p.status='planned' and (p.service_id is null or sv.id is not null)
 )
 select v.id::text as id,coalesce(v.service_id::text,'')::text as service_id,coalesce(v.application_element_id::text,'')::text as application_id,v.name,v.version,v.env,v.digest,v.sha,v.planned,
 coalesce(cur.version,'')::text as current,(coalesce(cur.version<>v.version or (cur.digest<>'' and v.digest<>'' and cur.digest<>v.digest),false)
 and exists(select 1 from deployments_live d where d.environment_id=v.environment_id and d.service_id=v.service_id and d.version=v.version and d.status='succeeded'))::boolean as replaced,
 encode(sha256(convert_to(coalesce(v.content,'')||coalesce((select string_agg(i.id::text||i.element_id::text,',' order by i.id)
 from release_manual_items i where (i.release_id=v.id or i.plan_id=v.id or i.plan_id in (select p.id from release_plans p where p.release_id=v.id)) and i.removed_at is null),'')
 ||coalesce((select string_agg(x.element_id::text||x.payload_hash,',' order by x.element_id) from release_attestations x where x.release_id=v.id),''),'UTF8')),'hex') as scope,
 qa.tests,qa.passed,qa.acceptance,qa.signed,
 (select count(*) from release_attestations x where x.release_id=v.id and x.payload_hash=v.content) as attested
 from versions v
 left join lateral (
  select count(i.id) filter(where i.status<>'na') as tests,count(i.id) filter(where i.status='passed') as passed,
    count(distinct s.id) filter(where s.acceptance_status<>'none') as acceptance,
    count(distinct s.id) filter(where s.acceptance_status='signed') as signed
  from changes c join test_sets s on s.tenant_id=c.tenant_id and (s.change_number=c.number or s.change_number=any(c.aliases))
  left join test_set_items i on i.tenant_id=s.tenant_id and i.test_set_id=s.id
  where c.id=sqlc.arg(change_id)::uuid and s.application_element_id=v.application_element_id and s.release=v.version
   and test_origin_counts(s.origin,s.application_element_id) and not test_set_superseded(s.origin,s.source_key)
 ) qa on true
 left join lateral (select d.version,d.digest from deployments_live d
 where d.service_id=v.service_id and d.environment_id=v.environment_id and d.status='succeeded' order by d.started_at desc,d.id desc limit 1) cur on true
 order by v.name,v.version,v.env,v.id;
