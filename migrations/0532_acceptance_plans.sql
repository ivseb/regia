-- Il ciclo principale identifica la consegna anche quando un'area deve
-- ancora pianificare le prove. Il piano non duplica gli esiti di esecuzione.
create table acceptance_plans (
 tenant_id uuid not null,
 anchor_id uuid not null,
 revision int not null default 1,
 final_member_id uuid,
 final_body_id uuid,
 condition_days int not null default 0 check(condition_days between 0 and 365),
 primary key(tenant_id,anchor_id),
 check(num_nonnulls(final_member_id,final_body_id)<=1),
 foreign key(tenant_id,anchor_id) references test_sets(tenant_id,id) on delete cascade,
 foreign key(tenant_id,final_member_id) references members(tenant_id,id),
 foreign key(tenant_id,final_body_id) references governance_bodies(tenant_id,id)
);
create index on acceptance_plans(tenant_id,final_member_id);
select enable_tenant_rls('acceptance_plans');

create table acceptance_targets (
 tenant_id uuid not null,
 anchor_id uuid not null,
 area_id uuid not null,
 cycle_id uuid,
 signer_id uuid not null,
 mandatory boolean not null,
 primary key(tenant_id,anchor_id,area_id),
 foreign key(tenant_id,anchor_id) references acceptance_plans(tenant_id,anchor_id) on delete cascade,
 foreign key(tenant_id,area_id) references work_areas(tenant_id,id),
 foreign key(tenant_id,cycle_id) references test_sets(tenant_id,id),
 foreign key(tenant_id,signer_id) references members(tenant_id,id)
);
create index on acceptance_targets(tenant_id,signer_id);
create index on acceptance_targets(tenant_id,cycle_id);
select enable_tenant_rls('acceptance_targets');

create table acceptance_requirements (
 tenant_id uuid not null,
 anchor_id uuid not null,
 requirement_id uuid not null,
 primary key(tenant_id,anchor_id,requirement_id),
 foreign key(tenant_id,anchor_id) references acceptance_plans(tenant_id,anchor_id) on delete cascade,
 foreign key(tenant_id,requirement_id) references elements(tenant_id,id)
);
create index on acceptance_requirements(tenant_id,requirement_id);
select enable_tenant_rls('acceptance_requirements');

create table acceptance_conditions (
 tenant_id uuid not null,
 id uuid not null default gen_random_uuid(),
 cycle_id uuid not null,
 defect_id uuid not null,
 owner_id uuid not null,
 verifier_id uuid not null,
 rationale text not null,
 workaround text not null,
 target_version text not null,
 due_on date not null,
 closed_at timestamptz,
 evidence text not null default '',
 renewed int not null default 0,
 primary key(tenant_id,id),
 unique(tenant_id,cycle_id,defect_id),
 foreign key(tenant_id,cycle_id) references test_sets(tenant_id,id),
 foreign key(tenant_id,defect_id) references test_defects(tenant_id,id),
 foreign key(tenant_id,owner_id) references members(tenant_id,id),
 foreign key(tenant_id,verifier_id) references members(tenant_id,id)
);
create index on acceptance_conditions(tenant_id,owner_id);
create index on acceptance_conditions(tenant_id,verifier_id);
select enable_tenant_rls('acceptance_conditions');

-- Il gate e i fatti del progetto usano la stessa lista degli obblighi mancanti.
create function acceptance_gaps(anchor uuid) returns table(area_id uuid) language sql stable as $$
 select t.area_id from acceptance_targets t join test_sets a on a.id=t.anchor_id
 left join test_sets s on s.id=t.cycle_id and s.origin='native' and s.cycle_kind='acceptance'
    and s.project_element_id=a.project_element_id and s.application_element_id=a.application_element_id
    and lower(s.release)=lower(a.release) and s.change_number=a.change_number
 where t.anchor_id=anchor and t.mandatory and
 (s.acceptance_status is distinct from 'signed' or exists(select from acceptance_conditions c
 join test_defects d on d.id=c.defect_id where c.cycle_id=s.id and c.closed_at is null
 and (c.due_on<current_date or d.severity not in ('low','medium'))))
$$;

create function acceptance_uncovered(anchor uuid) returns boolean language sql stable as $$
 select exists(select from acceptance_requirements q where q.anchor_id=anchor and not exists(
 select from acceptance_targets t join test_set_items i on i.test_set_id=t.cycle_id
 join relations r on r.source_id=i.test_case_id and r.target_id=q.requirement_id
 join relation_types rt on rt.id=r.type_id and rt.key='verifies'
 where t.anchor_id=q.anchor_id and t.mandatory and i.status in ('passed','failed')))
$$;

-- Ogni richiesta conserva i dati sottoposti a quella decisione. La versione
-- successiva dello stesso ciclo non può sovrascrivere il verbale precedente.
create table acceptance_records (
 tenant_id uuid not null,
 request_id uuid not null,
 cycle_id uuid not null,
 review jsonb not null,
 created_at timestamptz not null default now(),
 primary key(tenant_id,request_id),
 foreign key(tenant_id,request_id) references approval_requests(tenant_id,id) on delete cascade,
 foreign key(tenant_id,cycle_id) references test_sets(tenant_id,id)
);
create index on acceptance_records(tenant_id,cycle_id);
select enable_tenant_rls('acceptance_records');
