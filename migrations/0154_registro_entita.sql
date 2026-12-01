-- Registro delle informazioni DORA: le entità (internal/modules/risk/entities.go).
--
-- Il registro delle informazioni non elenca solo fornitori e contratti: dice anche quale entità
-- lo tiene e quali entità finanziarie del gruppo sono nel perimetro (LEI, nome, paese, tipo,
-- autorità competente, date di inclusione ed esclusione, entità madre), e quali di queste usano
-- ciascun accordo contrattuale con i fornitori ICT. Struttura nostra, ispirata ai modelli del
-- registro (norme tecniche di attuazione sul registro delle informazioni): da verificare sul
-- testo vigente.

create table ict_entities (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null,
  -- Codice LEI (ISO 17442): 18 caratteri alfanumerici e 2 cifre di controllo.
  lei text not null check (lei ~ '^[A-Z0-9]{18}[0-9]{2}$'),
  name text not null check (length(name) between 1 and 300),
  country text check (country ~ '^[A-Z]{2}$'),
  -- Tipo di entità finanziaria (ente creditizio, istituto di pagamento…): testo libero.
  entity_type text not null default '',
  competent_authority text not null default '',
  -- Una sola entità per organizzazione tiene il registro (indice unico parziale sotto).
  is_register_holder boolean not null default false,
  -- Entità madre: un'entità del registro oppure una società fuori dal perimetro (solo LEI e nome).
  parent_lei text check (parent_lei ~ '^[A-Z0-9]{18}[0-9]{2}$'),
  parent_name text not null default '',
  included_on date,
  excluded_on date,
  notes text not null default '',
  created_by uuid,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  constraint ict_entities_dates check (excluded_on is null or included_on is null or excluded_on >= included_on),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by)
);
create unique index ict_entities_lei_uq on ict_entities (tenant_id, lei);
create unique index ict_entities_holder_uq on ict_entities (tenant_id) where is_register_holder;
create index on ict_entities (tenant_id, created_by);
select enable_tenant_rls('ict_entities');

-- Quali entità usano un accordo contrattuale (e quindi i servizi ICT che fornisce).
create table ict_contract_entities (
  tenant_id uuid not null,
  contract_id uuid not null,
  entity_id uuid not null,
  primary key (tenant_id, contract_id, entity_id),
  foreign key (tenant_id, contract_id) references ict_contracts (tenant_id, id) on delete cascade,
  foreign key (tenant_id, entity_id) references ict_entities (tenant_id, id) on delete cascade
);
create index on ict_contract_entities (tenant_id, entity_id);
select enable_tenant_rls('ict_contract_entities');
