-- L'impronta del pacchetto è distinta dalla chiave di deduplicazione della decisione.
alter table gate_decisions add column artifact_digest text, add column override_scope text;
create index gate_decisions_scope on gate_decisions(tenant_id,override_scope) where override_scope is not null;

create or replace function change_scope_snapshot(t uuid, cid uuid, eid uuid) returns jsonb language sql stable as $$
 with apps as (
 select r.target_id as app from relations r join relation_types rt on rt.tenant_id=t and rt.id=r.type_id
 where r.tenant_id=t and r.source_id=eid and rt.key='change_concerns'
 ), plans as (
 select p.application_id app,p.service_id svc,p.version,coalesce(p.environment,'') env,'plan' as origin,
 p.id, p.planned_for, p.window_start,p.window_end, p.space_id
 from release_plans p where p.tenant_id=t and p.change_id=cid and p.status in ('planned','released')
 ), events as (
 select s.application_element_id app,r.service_id svc,r.version,coalesce(e.name,'') env,'release' as origin,r.id,r.released_at at_time,lower(r.digest) as digest
 from releases r join services s on s.tenant_id=t and s.id=r.service_id
 left join environments e on e.tenant_id=t and e.id=r.environment_id
 where r.tenant_id=t and r.change_id=cid and r.withdrawn_at is null
 union all
 select d.application_element_id,d.service_id,d.version,e.name,'deploy',d.id,d.started_at,lower(src.digest)
 from deployments_live d join deployments src on src.id=d.id and src.tenant_id=t join environments e on e.tenant_id=t and e.id=d.environment_id
 where d.tenant_id=t and d.change_id=cid and d.status='succeeded'
 ), latest as (
 select distinct on (app,svc,env) * from events order by app,svc,env,at_time desc,id desc
 ), targets as (
 select to_jsonb(p) || jsonb_build_object('digest',(select a.digest from latest a
 where a.app=p.app and a.svc=p.svc and a.version=p.version and a.digest is not null
 order by a.at_time desc,a.id desc limit 1)) item from plans p
 union all
 select jsonb_build_object('app',a.app,'svc',a.svc,'version',a.version,'env',a.env,'origin',a.origin,'digest',a.digest) from latest a
 where not exists(select from plans p where p.app=a.app and (p.svc is null or p.svc=a.svc))
 )
 select jsonb_build_object(
 'apps',coalesce((select jsonb_agg(app order by app) from apps),'[]'),
 'targets',coalesce((select jsonb_agg(item order by item) from targets),'[]'),
 'fields',(select jsonb_object_agg(k,md5(v::text)) from elements e,
 lateral jsonb_each(e.fields) f(k,v) where e.tenant_id=t and e.id=eid and k in
 ('classe_change','impatto_change','esposizione_change','rischio_change','modello_standard','finestra_inizio',
 'finestra_fine','istruzioni_deploy','strategia_rollback','file_configurazione','giorni_osservazione')))
$$;

-- Memorizza la prima impronta tecnica successiva alla firma senza riscrivere la firma.
create table change_artifacts (
 tenant_id uuid not null, change_id uuid not null, revision int not null,
 svc uuid not null, version text not null, digest text not null,
 bound_at timestamptz not null default clock_timestamp(),
 primary key(tenant_id,change_id,revision,svc,version),
 foreign key(tenant_id,change_id,revision) references change_scope_revisions(tenant_id,change_id,revision) on delete cascade
);
select enable_tenant_rls('change_artifacts');

create function change_artifact_seen() returns trigger language plpgsql as $$
declare c changes%rowtype; actual text; approved text;
begin
 actual:=lower(nullif(new.digest,''));
 if new.service_id is null or new.change_id is null then return null; end if;
 select * into c from changes where tenant_id=new.tenant_id and id=new.change_id and scope_revision>0 and scope_review='' for update;
 if not found then return null; end if;
 select a->>'digest' into approved from change_scope_revisions r
 cross join lateral jsonb_array_elements(r.snapshot->'targets') a
 where r.tenant_id=c.tenant_id and r.change_id=c.id and r.revision=c.scope_revision and r.superseded_at is null
 and a->>'svc'=new.service_id::text and a->>'version'=new.version and coalesce(a->>'digest','')<>'' and a->>'digest' is distinct from actual limit 1;
 if approved is not null then
  perform change_scope_expire(c.tenant_id,c.id,null,'version');
  return null;
 end if;
 if actual is null then
  if tg_op='UPDATE' and nullif(old.digest,'') is not null then perform change_scope_expire(c.tenant_id,c.id,null,'version'); end if;
  return null;
 end if;
 if c.authorized_at is null then
  if not exists(select from change_scope_revisions r cross join lateral jsonb_array_elements(r.snapshot->'targets') a
    where r.tenant_id=c.tenant_id and r.change_id=c.id and r.revision=c.scope_revision and r.superseded_at is null
    and a->>'svc'=new.service_id::text and a->>'version'=new.version and a->>'digest'=actual) then
    perform change_scope_expire(c.tenant_id,c.id,null,'version');
  end if;
  return null;
 end if;
 insert into change_artifacts(tenant_id,change_id,revision,svc,version,digest)
 values(c.tenant_id,c.id,c.scope_revision,new.service_id,new.version,actual) on conflict do nothing;
 if exists(select from change_artifacts where tenant_id=c.tenant_id and change_id=c.id and revision=c.scope_revision
    and svc=new.service_id and version=new.version and digest<>actual) then perform change_scope_expire(c.tenant_id,c.id,null,'version');end if;
 return null;
end $$;
create trigger change_track_release after insert or update of service_id,change_id,version,digest,withdrawn_at on releases
 for each row when (new.change_id is not null and new.withdrawn_at is null) execute function change_artifact_seen();
create trigger change_track_deploy after insert or update of service_id,change_id,version,digest,status on deployments
 for each row when (new.change_id is not null and new.status='succeeded') execute function change_artifact_seen();
