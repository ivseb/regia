-- Le bozze non sono elementi: niente ricerca, menzioni o versioni condivise prima della conferma.
create table kb_private_drafts (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  author_id uuid not null,
  space_id uuid not null,
  page_id uuid,
  parent_ref text not null default '',
  template text not null default '',
  title text not null,
  body text not null default '',
  note text not null default '',
  base_version integer not null default 0,
  revision integer not null default 1,
  updated_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, author_id) references members (tenant_id, id) on delete cascade,
  foreign key (tenant_id, space_id) references spaces (tenant_id, id) on delete cascade,
  foreign key (tenant_id, page_id) references elements (tenant_id, id) on delete cascade,
  unique (tenant_id, author_id, page_id)
);
create index kb_drafts_author on kb_private_drafts (tenant_id, author_id, updated_at desc);
select enable_tenant_rls('kb_private_drafts');
