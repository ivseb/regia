-- Le scelte di separazione valgono per la singola organizzazione. Le firme già rese non cambiano.
create table responsibility_rules (
 tenant_id uuid primary key references tenants(id) on delete cascade,
 rules jsonb not null default '{}', revision integer not null default 1
);
select enable_tenant_rls('responsibility_rules');

-- Riesame successivo, mai un veto sull'operazione dell'amministratore.
create table admin_reviews (
 tenant_id uuid not null references tenants(id) on delete cascade,
 id uuid not null default gen_random_uuid(), actor uuid not null, action text not null,
 element_id uuid, reason text not null default '', created_at timestamptz not null default now(),
 reviewed_by uuid, reviewed_at timestamptz, note text, primary key(tenant_id,id),
 check(reviewed_by is distinct from actor),
 foreign key(tenant_id,actor) references members(tenant_id,id),
 foreign key(tenant_id,reviewed_by) references members(tenant_id,id)
);
create index admin_reviews_pending on admin_reviews(tenant_id,created_at) where reviewed_at is null;
select enable_tenant_rls('admin_reviews');

-- Conserva la versione istruita anche se cambia il profilo dopo la richiesta.
alter table approval_requests add column controlled_version integer;
alter table plan_phases add column waiver text not null default '';
alter table value_observations add column approval_id uuid,
 add constraint value_decision_request foreign key(tenant_id,approval_id) references approval_requests(tenant_id,id);
create unique index value_by_approval on value_observations(tenant_id,approval_id) where approval_id is not null;
do $$
declare def text;
begin
 select pg_get_constraintdef(oid) into def from pg_constraint where conname='approval_requests_subject_check' and conrelid='approval_requests'::regclass;
 if def is not null and position('''value_review''' in def)=0 then
    execute 'alter table approval_requests drop constraint approval_requests_subject_check';
    execute 'alter table approval_requests add constraint approval_requests_subject_check ' || replace(def, '])', ', ''value_review''::text])');
 end if;
end $$;

-- Preparazione distinta per revisione della BIA.
create table bia_preparers(
 tenant_id uuid not null, bia_id uuid not null, member_id uuid not null,
 primary key(tenant_id,bia_id,member_id),
 foreign key(tenant_id,bia_id) references elements(tenant_id,id) on delete cascade,
 foreign key(tenant_id,member_id) references members(tenant_id,id)
);
select enable_tenant_rls('bia_preparers');

create table release_duties(
 tenant_id uuid not null, plan_id uuid not null, duty text not null check(duty in ('owner','executor','acceptance','authorizer')),
 member_id uuid not null, substitute_id uuid, primary key(tenant_id,plan_id,duty),
 check(member_id is distinct from substitute_id),
 foreign key(tenant_id,plan_id) references release_plans(tenant_id,id) on delete cascade,
 foreign key(tenant_id,member_id) references members(tenant_id,id),
 foreign key(tenant_id,substitute_id) references members(tenant_id,id)
);
create index release_duties_member on release_duties(tenant_id,member_id);
create index release_duties_substitute on release_duties(tenant_id,substitute_id);
select enable_tenant_rls('release_duties');
