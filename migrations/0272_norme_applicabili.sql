-- Norme a cui è soggetta l'organizzazione. Per ora una sola scelta: se si applica DORA (entità
-- finanziarie). Senza riga nel tenant vale lo schema DORA degli incidenti, se è attivo.
create table tenant_norme (
  tenant_id uuid primary key references tenants(id) on delete cascade,
  dora_applies boolean not null,
  updated_by uuid,
  updated_at timestamptz not null default now(),
  foreign key (tenant_id, updated_by) references members (tenant_id, id) on delete set null (updated_by)
);
create index on tenant_norme (tenant_id, updated_by);
select enable_tenant_rls('tenant_norme');

-- Tenant esistenti: DORA vale per chi ha già lo schema degli incidenti attivo o il quadro DORA caricato.
insert into tenant_norme (tenant_id, dora_applies)
select t.id,
       exists (select 1 from incident_schemes s where s.tenant_id = t.id and s.key = 'dora' and s.active)
    or exists (select 1 from frameworks f where f.owner_tenant_id = t.id and f.key = 'dora')
from tenants t
on conflict do nothing;
