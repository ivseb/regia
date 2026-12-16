-- La revisione indica l'istruttoria, non il numero di versione del software.
-- Si conservano solo gli id delle applicazioni. La visibilità si ricalcola alla lettura.
alter table changes add column scope_revision int not null default 0,
 add column scope_review text not null default '';

create table change_scope_revisions (
 tenant_id uuid not null, change_id uuid not null, revision int not null,
 snapshot jsonb not null, legacy boolean not null default false,
 submitted_at timestamptz not null default clock_timestamp(), submitted_by uuid,
 granted_at timestamptz, granted_by uuid, via text, decision_ref text,
 superseded_at timestamptz, reason text,
 primary key (tenant_id,change_id,revision),
 foreign key(tenant_id,change_id) references changes(tenant_id,id) on delete cascade
);
select enable_tenant_rls('change_scope_revisions');

-- Un piano resta identificabile anche dopo l'aggancio alla release. Una versione
-- ricevuta senza piano viene proposta solo per l'applicazione e servizio relativi.
create function change_scope_snapshot(t uuid, cid uuid, eid uuid) returns jsonb language sql stable as $$
 with apps as (
 select r.target_id as app from relations r join relation_types rt on rt.tenant_id=t and rt.id=r.type_id
 where r.tenant_id=t and r.source_id=eid and rt.key='change_concerns'
 ), plans as (
 select p.application_id app,p.service_id svc,p.version,coalesce(p.environment,'') env,'plan' as origin,
 p.id, p.planned_for, p.window_start,p.window_end, p.space_id
 from release_plans p where p.tenant_id=t and p.change_id=cid and p.status in ('planned','released')
 ), events as (
 select s.application_element_id app,r.service_id svc,r.version,coalesce(e.name,'') env,'release' as origin,r.id,r.released_at at_time
 from releases r join services s on s.tenant_id=t and s.id=r.service_id
 left join environments e on e.tenant_id=t and e.id=r.environment_id
 where r.tenant_id=t and r.change_id=cid and r.withdrawn_at is null
 union all
 select d.application_element_id,d.service_id,d.version,e.name,'deploy',d.id,d.started_at
 from deployments_live d join environments e on e.tenant_id=t and e.id=d.environment_id
 where d.tenant_id=t and d.change_id=cid and d.status='succeeded'
 ), latest as (
 select distinct on (app,svc,env) * from events order by app,svc,env,at_time desc,id desc
 ), targets as (
 select to_jsonb(p) item from plans p
 union all
 select jsonb_build_object('app',a.app,'svc',a.svc,'version',a.version,'env',a.env,'origin',a.origin) from latest a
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

-- Baseline di migrazione esplicita, senza attribuire una firma retroattiva.
do $$
declare tid uuid;
begin
 for tid in select id from tenants loop
  perform set_config('app.tenant_id',tid::text,true);
  insert into change_scope_revisions(tenant_id,change_id,revision,snapshot,legacy,granted_at,granted_by,via,decision_ref)
  select tid,c.id,1,change_scope_snapshot(tid,c.id,c.element_id),true,c.authorized_at,c.authorized_by,c.authorized_via,c.authorization_ref
  from changes c where c.tenant_id=tid and c.kind='change' and c.element_id is not null and
   (c.authorized_at is not null or exists(select from approval_requests a where a.tenant_id=tid and a.element_id=c.element_id
    and a.stage='In autorizzazione' and a.status='pending'));
  update changes c set scope_revision=1 where c.tenant_id=tid and exists
   (select from change_scope_revisions r where r.tenant_id=tid and r.change_id=c.id);
 end loop;
end $$;

-- Invalida nella transazione di scrittura anche se si usa la scheda generica,
-- il calendario o un'integrazione. Non cancella mai decisioni o deploy.
create function change_scope_expire(t uuid,cid uuid,eid uuid,why text) returns void language plpgsql as $$
declare x record;
begin
 for x in update changes set scope_review=why, authorized_at=null, authorized_by=null, authorized_via=null,
  authorization_ref=null, updated_at=clock_timestamp()
  where tenant_id=t and (id=cid or element_id=eid) and scope_revision>0 and scope_review=''
  returning id,scope_revision loop
  update change_scope_revisions set superseded_at=clock_timestamp(),reason=why
   where tenant_id=t and change_id=x.id and revision=x.scope_revision and superseded_at is null;
 end loop;
end $$;

create function change_scope_link() returns trigger language plpgsql as $$
begin
 if tg_op<>'INSERT' and exists(select from relation_types where tenant_id=old.tenant_id and id=old.type_id and key='change_concerns') then
  perform change_scope_expire(old.tenant_id,null,old.source_id,'apps');
 end if;
 if tg_op<>'DELETE' and exists(select from relation_types where tenant_id=new.tenant_id and id=new.type_id and key='change_concerns') then
  perform change_scope_expire(new.tenant_id,null,new.source_id,'apps');
 end if;
 return null;
end $$;
create trigger change_review_link after insert or delete or update of type_id,source_id,target_id on relations
 for each row execute function change_scope_link();

create function change_scope_plan() returns trigger language plpgsql as $$
begin
 if tg_op='UPDATE' and (old.application_id,old.service_id,old.space_id,old.version,old.environment,old.change_id,old.planned_for,old.window_start,old.window_end,old.status='cancelled')
 is not distinct from (new.application_id,new.service_id,new.space_id,new.version,new.environment,new.change_id,new.planned_for,new.window_start,new.window_end,new.status='cancelled') then return null; end if;
 if tg_op<>'INSERT' and old.change_id is not null and old.status<>'cancelled' then
  perform change_scope_expire(old.tenant_id,old.change_id,null,'plan');
 end if;
 if tg_op<>'DELETE' and new.change_id is not null and new.status<>'cancelled' then
  perform change_scope_expire(new.tenant_id,new.change_id,null,'plan');
 end if;
 return null;
end $$;
create trigger change_review_plan after insert or delete or update on release_plans for each row execute function change_scope_plan();

create function change_scope_fields() returns trigger language plpgsql as $$
begin
 if exists(select from changes where tenant_id=new.tenant_id and element_id=new.id and scope_revision>0)
 and exists(select from unnest(array['classe_change','impatto_change','esposizione_change','rischio_change','modello_standard',
 'finestra_inizio','finestra_fine','istruzioni_deploy','strategia_rollback','file_configurazione','giorni_osservazione']) k
 where old.fields->k is distinct from new.fields->k) then
  perform change_scope_expire(new.tenant_id,null,new.id,'fields');
 end if;
 return null;
end $$;
create trigger change_review_fields after update of fields on elements for each row
 when (old.fields is distinct from new.fields) execute function change_scope_fields();

-- Standard, CAB, responsabile e integrazioni passano tutti dalla stessa anagrafica.
create function change_scope_grant() returns trigger language plpgsql as $$
begin
 if new.authorized_at is null or new.element_id is null or new.kind<>'change' then return new; end if;
 update change_scope_revisions set granted_at=new.authorized_at,granted_by=new.authorized_by,
 via=new.authorized_via,decision_ref=new.authorization_ref
 where tenant_id=new.tenant_id and change_id=new.id and revision=new.scope_revision
 and granted_at is null and superseded_at is null;
 if not found then
  new.scope_revision:=new.scope_revision+1;
  insert into change_scope_revisions(tenant_id,change_id,revision,snapshot,granted_at,granted_by,via,decision_ref)
   values(new.tenant_id,new.id,new.scope_revision,change_scope_snapshot(new.tenant_id,new.id,new.element_id),
    new.authorized_at,new.authorized_by,new.authorized_via,new.authorization_ref);
 end if;
 new.scope_review:='';
 return new;
end $$;
create trigger change_review_grant before update of authorized_at on changes for each row execute function change_scope_grant();

create table change_scope_bindings(
 tenant_id uuid not null, change_id uuid not null, revision int not null,app uuid not null,svc uuid not null,version text not null,
 primary key(tenant_id,change_id,revision,app,svc),
 foreign key(tenant_id,change_id,revision) references change_scope_revisions(tenant_id,change_id,revision) on delete cascade
);
select enable_tenant_rls('change_scope_bindings');

-- Un consuntivo resta un fatto. Durante la decisione nuovi dati tecnici
-- richiedono un riesame. Dopo, una versione diversa da quella fissata
-- non eredita la firma. I piani coincidenti non vanno invalidati all'arrivo.
create function change_scope_observed(t uuid,cid uuid,aid uuid,sid uuid,v text,env_id uuid) returns void language plpgsql as $$
declare snap jsonb; pending boolean; env text;
begin
 select r.snapshot,r.granted_at is null into snap,pending from changes c
 join change_scope_revisions r on r.tenant_id=c.tenant_id and r.change_id=c.id and r.revision=c.scope_revision
 where c.tenant_id=t and c.id=cid and c.scope_review='' for update of c;
 if not found then return; end if;
 select lower(name) into env from environments where tenant_id=t and id=env_id;
 if exists(select from jsonb_array_elements(snap->'targets') a where a->>'app'=aid::text
  and (a->>'svc' is null or a->>'svc'=sid::text) and a->>'version'=v
  and (a->>'origin'<>'plan' or a->>'env'='' or lower(a->>'env')=env)) then return; end if;
 -- Con la sola applicazione dichiarata il primo artefatto osservato
 -- fissa la versione del servizio. Una build successiva riapre il controllo.
 if not pending and (snap->'apps') ? aid::text and sid is not null
 and not exists(select from jsonb_array_elements(snap->'targets') a where a->>'app'=aid::text) then
  insert into change_scope_bindings(tenant_id,change_id,revision,app,svc,version)
  select t,cid,scope_revision,aid,sid,v from changes where tenant_id=t and id=cid
  on conflict do nothing;
  if exists(select from change_scope_bindings b join changes c on c.tenant_id=b.tenant_id and c.id=b.change_id
   where b.tenant_id=t and b.change_id=cid and b.revision=c.scope_revision and b.app=aid and b.svc=sid and b.version=v) then return; end if;
  perform change_scope_expire(t,cid,null,'version');
  return;
 end if;
 if pending or not ((snap->'apps') ? aid::text)
  or exists(select from jsonb_array_elements(snap->'targets') a where a->>'app'=aid::text)
 then perform change_scope_expire(t,cid,null,'version'); end if;
end $$;

create function change_release_version() returns trigger language plpgsql as $$
declare a uuid;
begin
 if tg_op='UPDATE' and (old.service_id,old.environment_id,old.change_id,old.version,old.withdrawn_at)
  is not distinct from (new.service_id,new.environment_id,new.change_id,new.version,new.withdrawn_at) then return null; end if;
 if tg_op='UPDATE' and old.change_id is not null and (old.change_id is distinct from new.change_id or new.withdrawn_at is not null) then
  perform change_scope_expire(old.tenant_id,old.change_id,null,'version');
 end if;
 if new.change_id is not null and new.withdrawn_at is null then
  select application_element_id into a from services where tenant_id=new.tenant_id and id=new.service_id;
  perform change_scope_observed(new.tenant_id,new.change_id,a,new.service_id,new.version,new.environment_id);
 end if;
 return null;
end $$;
create trigger change_review_release after insert or update of service_id,environment_id,change_id,version,withdrawn_at on releases
 for each row execute function change_release_version();

create function change_deployed_version() returns trigger language plpgsql as $$
begin
 if tg_op='UPDATE' and (old.application_element_id,old.service_id,old.environment_id,old.change_id,old.version,old.status)
  is not distinct from (new.application_element_id,new.service_id,new.environment_id,new.change_id,new.version,new.status) then return null; end if;
 perform change_scope_observed(new.tenant_id,new.change_id,new.application_element_id,new.service_id,new.version,new.environment_id);
 return null;
end $$;
create trigger change_review_deploy after insert or update of application_element_id,service_id,environment_id,change_id,version,status on deployments
 for each row when (new.change_id is not null and new.status='succeeded') execute function change_deployed_version();

-- Un ritiro o un rifiuto chiude l'istruttoria anche quando non è cambiato
-- il piano. Una successiva autorizzazione standard avrà una revisione nuova.
create function change_scope_withdrawn() returns trigger language plpgsql as $$
begin
 update change_scope_revisions r set superseded_at=clock_timestamp(),reason=new.status
 from changes c where c.tenant_id=new.tenant_id and c.element_id=new.element_id and c.tenant_id=r.tenant_id
  and c.id=r.change_id and c.scope_revision=r.revision and r.granted_at is null and r.superseded_at is null;
 return null;
end $$;
create trigger change_review_withdrawn after update of status on approval_requests for each row
 when (new.stage='In autorizzazione' and old.status='pending' and new.status in ('cancelled','rejected'))
 execute function change_scope_withdrawn();
