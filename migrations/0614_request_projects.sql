-- Una richiesta può avere più progetti. Uno solo ne porta budget e interventi (carries_request_scope): gli altri hanno
-- piano e conti propri, così gli importi e i work package della richiesta non si contano due volte.
alter table project_requests
  drop constraint project_requests_pkey,
  add constraint project_requests_pkey primary key (tenant_id, request_id, project_id),
  add column carries_request_scope boolean not null default true,
  add column creation_key uuid,
  add constraint project_requests_creation_key_scope check (creation_key is null or not carries_request_scope);

create unique index project_requests_scope_key on project_requests (tenant_id, request_id) where carries_request_scope;
-- La chiave scelta da chi crea il progetto aggiuntivo: un tentativo ripetuto ritrova lo stesso progetto.
create unique index project_requests_creation_key on project_requests (tenant_id, request_id, creation_key) where creation_key is not null;

-- La famiglia di costo di una richiesta non comprende i progetti aggiuntivi nati sotto di lei (richieste riservate).
create or replace function public.finance_family(p uuid) returns table(id uuid) language sql stable as $$
  with recursive fam(id) as (
    select p
    union
    select x.element_id from ext_impact x where x.request_id = p
    union
    select e.id from elements e join fam f on e.parent_id = f.id
    where e.deleted_at is null and not exists (select 1 from project_requests pr
      where pr.tenant_id = e.tenant_id and pr.request_id = f.id and pr.project_id = e.id and not pr.carries_request_scope))
  select id from fam
$$;
