-- I giorni lavorativi passati in attesa di chiarimenti: la data di scadenza slitta ma non dice di quanto, e senza questo
-- numero il tempo di risposta di un team comprende anche quello in cui aspettava chi compila.
alter table ext_review add column paused_days integer not null default 0 check (paused_days >= 0);

-- Una fotografia di come stavano i progetti quando chi li governa ha fatto il punto: il confronto con oggi dice quali sono
-- peggiorati e quali sono tornati in regola. states: identificativo del progetto → stato.
create table project_oversight_points (
    tenant_id uuid not null references tenants(id) on delete cascade,
    id uuid not null default gen_random_uuid(),
    taken_at timestamptz not null default now(),
    taken_by uuid,
    states jsonb not null default '{}',
    primary key (tenant_id, id),
    foreign key (tenant_id, taken_by) references members(tenant_id, id) on delete set null (taken_by)
);
create index project_oversight_points_latest on project_oversight_points (tenant_id, taken_at desc);
create index project_oversight_points_taken_by on project_oversight_points (tenant_id, taken_by);
select enable_tenant_rls('project_oversight_points');
grant select, insert, update, delete on project_oversight_points to mytrack_app;

-- Chi governa i progetti ha riletto un passo saltato: resta scritto chi e quando. kind dice da quale registro viene la voce
-- (un passaggio, una deroga, un intervento d'ufficio), item_id quale.
create table project_oversight_reads (
    tenant_id uuid not null references tenants(id) on delete cascade,
    kind text not null check (kind in ('passage', 'waiver', 'by_admin')),
    item_id text not null check (length(item_id) between 1 and 64),
    read_at timestamptz not null default now(),
    read_by uuid,
    primary key (tenant_id, kind, item_id),
    foreign key (tenant_id, read_by) references members(tenant_id, id) on delete set null (read_by)
);
create index project_oversight_reads_read_by on project_oversight_reads (tenant_id, read_by);
select enable_tenant_rls('project_oversight_reads');
grant select, insert, update, delete on project_oversight_reads to mytrack_app;

-- Il governo dei progetti cerca gli interventi d'ufficio per elemento.
create index admin_reviews_element on admin_reviews (tenant_id, element_id) where element_id is not null;

-- Gli elementi che appartengono a un progetto: il progetto, le sue voci, le valutazioni e le pagine del piano documentale.
create function project_scope(p_projects uuid[]) returns table(project_id uuid, element_id uuid)
language sql stable as $$
    select p.id, p.id from unnest(p_projects) as p(id)
    union
    select e.parent_id, e.id from elements e where e.parent_id = any(p_projects) and e.deleted_at is null
    union
    select w.project_id, w.element_id from ext_work_package w where w.project_id = any(p_projects)
    union
    select x.project_id, x.element_id from ext_review x where x.project_id = any(p_projects)
    union
    select d.project_id, d.kb_page_id from ext_deliverable d
    where d.project_id = any(p_projects) and d.kb_page_id is not null and d.status <> 'cancelled'
$$;
