-- Lo spazio precede gli elementi operativi. Nessuna indicizzazione, automazione
-- o visibilità ereditata dal Demand. Le fonti private sono isolate anche in SQL.
create table discovery_config (
 tenant_id uuid primary key default app_tenant() references tenants(id) on delete cascade,
 creators uuid[] not null default '{}', ai boolean not null default false,
 repositories text[] not null default '{}'
);
select enable_tenant_rls('discovery_config');
create table discoveries (
 tenant_id uuid not null default app_tenant(), id uuid not null default gen_random_uuid(),
 owner_id uuid not null, title text not null, goal text not null, rev int not null default 1,
 archived boolean not null default false, changed timestamptz not null default now(),
 primary key(tenant_id,id), foreign key(tenant_id,owner_id) references members(tenant_id,id)
);
select enable_tenant_rls('discoveries');
create index discovery_recent on discoveries(tenant_id,changed desc,id);
create table discovery_members (
 tenant_id uuid not null default app_tenant(), discovery_id uuid not null, member_id uuid not null,
 access text not null check(access in ('read','edit','publish')),
 primary key(tenant_id,discovery_id,member_id),
 foreign key(tenant_id,member_id) references members(tenant_id,id),
 foreign key(tenant_id,discovery_id) references discoveries(tenant_id,id) on delete cascade
);
select enable_tenant_rls('discovery_members');
create index discovery_by_member on discovery_members(tenant_id,member_id,discovery_id);
create table discovery_overrides (
 tenant_id uuid not null default app_tenant(), discovery_id uuid not null, member_id uuid not null,
 session_hash text not null, reason text not null, expires timestamptz not null,
 primary key(tenant_id,discovery_id,member_id,session_hash),
 foreign key(tenant_id,discovery_id) references discoveries(tenant_id,id) on delete cascade,
 foreign key(tenant_id,member_id) references members(tenant_id,id)
);
select enable_tenant_rls('discovery_overrides');

create function discovery_visible(d uuid) returns boolean language sql stable security invoker as $$
 select exists (select from discoveries where id=d and owner_id=app_member())
 or exists (select from discovery_members where discovery_id=d and member_id=app_member())
 or exists (select from discovery_overrides where discovery_id=d and member_id=app_member()
  and session_hash=current_setting('regia.discovery_override',true) and expires>now())
$$;
create table discovery_sources (
 tenant_id uuid not null default app_tenant(), discovery_id uuid not null,
 id uuid not null default gen_random_uuid(), version int not null, author_id uuid not null,
 title text not null, kind text not null, body text not null, digest text not null,
 private boolean not null default true, added timestamptz not null default now(),
 primary key(tenant_id,discovery_id,id,version),
 foreign key(tenant_id,discovery_id) references discoveries(tenant_id,id) on delete cascade,
 foreign key(tenant_id,author_id) references members(tenant_id,id)
);
select enable_tenant_rls('discovery_sources');
create policy discovery_source_read on discovery_sources as restrictive for select using (
 discovery_visible(discovery_id) and (not private or author_id=app_member() or
 exists(select from discovery_overrides o where o.discovery_id=discovery_sources.discovery_id
 and o.member_id=app_member() and o.session_hash=current_setting('regia.discovery_override',true) and o.expires>now())));
create index discovery_digest on discovery_sources(tenant_id,discovery_id,digest);
create table discovery_notes (
 tenant_id uuid not null default app_tenant(), discovery_id uuid not null,
 id uuid not null default gen_random_uuid(), version int not null, author_id uuid not null,
 kind text not null check(kind in ('vision','question','decision','analysis','candidate')),
 content jsonb not null, added timestamptz not null default now(),
 primary key(tenant_id,discovery_id,id,version),
 foreign key(tenant_id,discovery_id) references discoveries(tenant_id,id) on delete cascade,
 foreign key(tenant_id,author_id) references members(tenant_id,id)
);
select enable_tenant_rls('discovery_notes');
create policy discovery_note_read on discovery_notes as restrictive for select using (discovery_visible(discovery_id));
create unique index discovery_vision on discovery_notes(tenant_id,discovery_id,version) where kind='vision';
-- Una proposta pubblicabile per richiesta, con revisioni immutabili.
create table discovery_publications (
 tenant_id uuid not null default app_tenant(),discovery_id uuid not null,candidate_id uuid not null,
 version int not null, request_id uuid not null, request_version int not null, at timestamptz not null default now(),
 primary key(tenant_id,discovery_id,candidate_id,version),
 foreign key(tenant_id,discovery_id,candidate_id,version) references discovery_notes(tenant_id,discovery_id,id,version),
 foreign key(tenant_id,request_id) references ext_demand(tenant_id,element_id) on delete cascade
);
select enable_tenant_rls('discovery_publications');
create index discovery_request on discovery_publications(tenant_id,request_id,version desc);
create table discovery_transfers (
 tenant_id uuid not null default app_tenant(), request_id uuid not null, project_id uuid not null,
 version int not null, mapping jsonb, at timestamptz not null default now(),
 primary key(tenant_id,request_id,project_id),
 foreign key(tenant_id,request_id) references ext_demand(tenant_id,element_id) on delete cascade,
 foreign key(tenant_id,project_id) references elements(tenant_id,id) on delete cascade
);
select enable_tenant_rls('discovery_transfers');
-- Sintesi per persona e per versione. Non condivise con altri.
create table discovery_summaries (
 tenant_id uuid not null default app_tenant(),discovery_id uuid not null, member_id uuid not null,
 digest text not null, result jsonb not null, expires timestamptz not null default now()+interval '7 days',
 primary key(tenant_id,discovery_id,member_id,digest),
 foreign key(tenant_id,discovery_id) references discoveries(tenant_id,id) on delete cascade,
 foreign key(tenant_id,member_id) references members(tenant_id,id)
);
select enable_tenant_rls('discovery_summaries');
create policy discovery_personal on discovery_summaries as restrictive for select using (member_id=app_member() and discovery_visible(discovery_id));

-- Ogni richiesta di approvazione si riferisce alla revisione realmente presentata.
-- Il contenuto privato non viene duplicato nel circuito delle approvazioni.
create table discovery_gates (
 tenant_id uuid not null default app_tenant(),approval_id uuid not null,
 request_id uuid not null,version int not null,request_version int not null,unchanged boolean not null,
 primary key(tenant_id,approval_id),
 foreign key(tenant_id,approval_id) references approval_requests(tenant_id,id) on delete cascade
);
select enable_tenant_rls('discovery_gates');
create index discovery_gates_request on discovery_gates(tenant_id,request_id);
alter table discovery_publications add column fingerprint text not null;
create function discovery_gate_capture() returns trigger language plpgsql security invoker as $$
begin
 insert into discovery_gates(tenant_id,approval_id,request_id,version,request_version,unchanged)
 select new.tenant_id,new.id,p.request_id,p.version,e.version,
 p.fingerprint=encode(sha256(convert_to(e.title||chr(10)||coalesce(e.body_text,''),'UTF8')),'hex')
 from discovery_publications p join elements e on e.id=p.request_id and e.tenant_id=p.tenant_id
 where p.tenant_id=new.tenant_id and p.request_id=new.element_id order by p.version desc limit 1;
 return new;
end $$;
create trigger discovery_gate_insert after insert on approval_requests
 for each row when (new.subject='stage_gate') execute function discovery_gate_capture();

-- Avviso personale nella directory, senza testi privati in notifiche o email.
create table discovery_reads (
 tenant_id uuid not null default app_tenant(), discovery_id uuid not null, member_id uuid not null default app_member(),
 rev int not null, primary key(tenant_id,discovery_id,member_id),
 foreign key(tenant_id,discovery_id) references discoveries(tenant_id,id) on delete cascade,
 foreign key(tenant_id,member_id) references members(tenant_id,id) on delete cascade
);
select enable_tenant_rls('discovery_reads');
create policy discovery_reads_mine on discovery_reads as restrictive for all
 using(member_id=app_member()) with check(member_id=app_member() and discovery_visible(discovery_id));
