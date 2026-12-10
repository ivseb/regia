-- Portale del richiedente: gli allegati si aggiungono già nel modulo, anche in bozza. Il file sta nell'archivio
-- degli allegati (per hash); qui restano i dati del file legati alla bozza. All'invio diventano allegati della
-- richiesta; se la bozza si cancella, spariscono con lei.
create table portal_draft_files (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  draft_id uuid not null,
  member_id uuid not null,
  name text not null check (length(name) between 1 and 255),
  mime_type text not null,
  size_bytes bigint not null check (size_bytes >= 0),
  sha256 bytea not null,
  width integer,
  height integer,
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, draft_id) references portal_drafts (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete cascade
);
create index on portal_draft_files (tenant_id, draft_id);
create index on portal_draft_files (tenant_id, member_id);
select enable_tenant_rls('portal_draft_files');

-- «Urgenza» del modulo del portale senza criterio: nelle organizzazioni che hanno ancora il campo di partenza e un aiuto
-- vuoto si scrive come si sceglie (chi l'ha già personalizzato non si tocca).
update field_defs set help = 'Alta: serve entro il trimestre o c''è una scadenza esterna. Media: serve entro l''anno. Bassa: può aspettare.'
where key = 'urgenza' and data_type = 'enum' and coalesce(help, '') = '';
