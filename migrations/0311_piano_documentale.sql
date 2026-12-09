-- Piano documentale (docs/guide/10-documenti.md, docs/sviluppo/progetti.md): quali documenti servono a un progetto, secondo
-- i suoi dati (dimensione, metodologia...). E' configurazione dell'organizzazione, non codice: ogni riga dice quale documento,
-- a quale condizione, entro quale fase del piano, chi lo scrive e chi lo approva (facoltativo), da quale modello di pagina nasce.
create table document_plan_rows (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  key text not null check (key ~ '^[a-z][a-z0-9_]{0,62}$'),
  name text not null check (length(name) between 1 and 200),
  -- Condizione nel linguaggio delle regole sui fatti del progetto (vuota = per ogni progetto).
  condition text not null default '' check (length(condition) <= 2000),
  -- Fase del piano (per nome) entro cui il documento serve; vuoto = nessuna fase.
  phase_name text not null default '' check (length(phase_name) <= 200),
  -- Chi scrive e chi approva: un ruolo del progetto (stakeholder_roles.key) oppure un gruppo.
  author_role text not null default '' check (length(author_role) <= 64),
  author_group_id uuid,
  reviewer_role text not null default '' check (length(reviewer_role) <= 64),
  approver_role text not null default '' check (length(approver_role) <= 64),
  approver_group_id uuid,
  -- Modello di pagina (kb_templates.key); vuoto = pagina bianca.
  template_key text not null default '' check (length(template_key) <= 63),
  source text not null default '' check (length(source) <= 500),
  ordinal integer not null default 0,
  archived boolean not null default false,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, author_group_id) references groups (tenant_id, id) on delete set null (author_group_id),
  foreign key (tenant_id, approver_group_id) references groups (tenant_id, id) on delete set null (approver_group_id)
);
create unique index document_plan_rows_key_uq on document_plan_rows (tenant_id, key);
create index on document_plan_rows (tenant_id, author_group_id);
create index on document_plan_rows (tenant_id, approver_group_id);
create trigger document_plan_rows_updated before update on document_plan_rows for each row execute function set_updated_at();
select enable_tenant_rls('document_plan_rows');

-- Impostazioni del piano documentale del tenant (una riga).
create table document_plan_settings (
  tenant_id uuid primary key references tenants(id) on delete cascade,
  -- Spazio di documentazione dove nascono le pagine (vuoto = il primo spazio di documentazione).
  space_key text not null default '' check (length(space_key) <= 20),
  -- Cancello di fase: 'block' = non si chiede finche' mancano documenti; 'warn' = si chiede e i documenti si elencano.
  gate_mode text not null default 'block' check (gate_mode in ('block', 'warn'))
);
select enable_tenant_rls('document_plan_settings');

-- Deliverable interni: un documento richiesto dal piano, legato alla sua pagina controllata. Senza work package.
alter table ext_deliverable alter column work_package_id drop not null;
alter table ext_deliverable add column internal boolean not null default false;
alter table ext_deliverable add column kb_page_id uuid;
alter table ext_deliverable add column plan_row_key text;
alter table ext_deliverable add column plan_phase_id uuid;
alter table ext_deliverable add column author_member_id uuid;
alter table ext_deliverable add column author_group_id uuid;
-- «Non piu' richiesto»: la condizione e' tornata falsa e il documento non era approvato (annullato con nota, mai cancellato).
alter table ext_deliverable add column no_longer_required boolean not null default false;
-- Versione del testo con cui l'autore ha chiuso un documento senza approvatore (per il fascicolo).
alter table ext_deliverable add column completed_version integer;
-- Vincolo: interno se e solo se ha la pagina (e la chiave della riga); altrimenti ha il work package.
alter table ext_deliverable add constraint ext_deliverable_internal_chk
  check ((internal and kb_page_id is not null and plan_row_key is not null and work_package_id is null)
      or (not internal and kb_page_id is null and plan_row_key is null and work_package_id is not null));
alter table ext_deliverable add constraint ext_deliverable_page_fk
  foreign key (tenant_id, kb_page_id) references elements (tenant_id, id) on delete set null (kb_page_id);
alter table ext_deliverable add constraint ext_deliverable_phase_fk
  foreign key (tenant_id, plan_phase_id) references plan_phases (tenant_id, id) on delete set null (plan_phase_id);
alter table ext_deliverable add constraint ext_deliverable_author_member_fk
  foreign key (tenant_id, author_member_id) references members (tenant_id, id) on delete set null (author_member_id);
alter table ext_deliverable add constraint ext_deliverable_author_group_fk
  foreign key (tenant_id, author_group_id) references groups (tenant_id, id) on delete set null (author_group_id);
create unique index ext_deliverable_plan_uq on ext_deliverable (tenant_id, project_id, plan_row_key) where internal;
create index on ext_deliverable (tenant_id, kb_page_id);
create index on ext_deliverable (tenant_id, plan_phase_id);
create index on ext_deliverable (tenant_id, author_member_id);
create index on ext_deliverable (tenant_id, author_group_id);
