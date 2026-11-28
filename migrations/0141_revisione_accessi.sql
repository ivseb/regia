-- Revisione periodica degli accessi e accessi alle applicazioni del catalogo
-- (docs/sviluppo/revisione-accessi.md, internal/modules/access).
--
-- Una campagna fotografa al lancio le voci da rivedere: ruoli, gruppi ed esterni di Regia
-- (kind = 'regia') oppure i conti delle applicazioni importati (kind = 'applications'). Ogni
-- voce ha un revisore, che conferma o revoca. La campagna chiusa non cambia più: resta lo storico
-- per l'auditor, con l'evidenza automatica della conformità (collettore iam.access_review).

create table access_campaigns (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  number integer not null,
  kind text not null check (kind in ('regia', 'applications')),
  title text not null,
  description text not null default '',
  status text not null default 'draft' check (status in ('draft', 'open', 'closed')),
  -- Perimetro: {"roles": [..], "groups": [..], "group_roles": bool, "externals": bool, "applications": [..]}
  scope jsonb not null default '{}',
  default_reviewer_id uuid,
  -- Revisori diversi dal predefinito: {"group:<id>": member, "role:<id>": member, "app:<id>": member, "externals": member}
  reviewers jsonb not null default '{}',
  due_on date,
  reminder_days integer not null default 7 check (reminder_days between 1 and 60),
  undecided text not null default 'keep' check (undecided in ('keep', 'revoke')),
  evidence_valid_days integer not null default 365 check (evidence_valid_days between 1 and 1095),
  evidence jsonb not null default '[]',          -- [{"key": "GRC-12", "application": "APP-3"}]
  evidence_note text not null default '',
  created_by uuid,
  created_at timestamptz not null default now(),
  launched_by uuid,
  launched_at timestamptz,
  closed_by uuid,
  closed_at timestamptz,
  overdue_noticed_on date,
  primary key (tenant_id, id),
  foreign key (tenant_id, default_reviewer_id) references members (tenant_id, id) on delete set null (default_reviewer_id),
  foreign key (tenant_id, created_by) references members (tenant_id, id) on delete set null (created_by),
  foreign key (tenant_id, launched_by) references members (tenant_id, id) on delete set null (launched_by),
  foreign key (tenant_id, closed_by) references members (tenant_id, id) on delete set null (closed_by)
);
create unique index access_campaigns_number_uq on access_campaigns (tenant_id, number);
create index on access_campaigns (tenant_id, status);
create index on access_campaigns (tenant_id, default_reviewer_id);
create index on access_campaigns (tenant_id, created_by);
create index on access_campaigns (tenant_id, launched_by);
create index on access_campaigns (tenant_id, closed_by);
select enable_tenant_rls('access_campaigns');

-- Conti delle applicazioni: la fotografia dell'ultimo import, uno per identificativo nell'applicazione.
create table app_accounts (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  application_id uuid not null,
  account_key text not null,                     -- identificativo del conto nell'applicazione
  email text not null default '',
  display_name text not null default '',
  roles text[] not null default '{}',
  privileged boolean not null default false,
  last_login_at timestamptz,
  member_id uuid,                                -- membro di Regia con la stessa email
  status text not null default 'active' check (status in ('active', 'removed')),
  first_seen_at timestamptz not null default now(),
  last_seen_at timestamptz not null default now(),
  removed_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete set null (member_id)
);
create unique index app_accounts_key_uq on app_accounts (tenant_id, application_id, lower(account_key));
create index on app_accounts (tenant_id, member_id);
select enable_tenant_rls('app_accounts');

create table app_account_imports (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  application_id uuid not null,
  source text not null check (source in ('csv', 'api')),
  mode text not null check (mode in ('full', 'delta')),
  actor_member_id uuid,
  counts jsonb not null default '{}',            -- added, removed, changed, unchanged, unmatched, verified
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, actor_member_id) references members (tenant_id, id) on delete set null (actor_member_id)
);
create index on app_account_imports (tenant_id, application_id, created_at desc);
create index on app_account_imports (tenant_id, actor_member_id);
select enable_tenant_rls('app_account_imports');

-- Voci di una campagna. Le etichette e l'istantanea restano anche se la persona, il ruolo, il
-- gruppo o il conto spariscono: sono lo storico.
create table access_review_items (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  campaign_id uuid not null,
  kind text not null check (kind in ('role', 'group', 'group_role', 'membership', 'app_role')),
  member_id uuid,
  group_id uuid,
  role_id uuid,
  assignment_id uuid,                            -- role_assignments.id (senza vincolo: può sparire)
  application_id uuid,
  account_id uuid,
  app_role text not null default '',
  subject_label text not null,
  target_label text not null,
  snapshot jsonb not null default '{}',
  reviewer_id uuid,
  decision text not null default 'pending' check (decision in ('pending', 'keep', 'revoke')),
  decided_by uuid,
  decided_at timestamptz,
  auto_decided boolean not null default false,
  note text not null default '',
  -- Esito della revoca: applied (tolta in Regia), to_apply (manca il permesso a chi ha deciso),
  -- idp_todo / idp_done (gruppo governato dall'IdP), app_requested / app_verified (applicazione),
  -- manual_done (segnata eseguita con una nota), gone (non c'era più), failed (rifiutata, con il motivo).
  outcome text not null default 'none'
    check (outcome in ('none', 'applied', 'to_apply', 'idp_todo', 'idp_done', 'app_requested', 'app_verified', 'manual_done', 'gone', 'failed')),
  outcome_code text not null default '',          -- motivo stabile (es. admin.escalation), tradotto dall'interfaccia
  outcome_note text not null default '',          -- nota di chi ha segnato la revoca eseguita
  outcome_by uuid,
  outcome_at timestamptz,
  reminded_at timestamptz,
  primary key (tenant_id, id),
  foreign key (tenant_id, campaign_id) references access_campaigns (tenant_id, id) on delete cascade,
  foreign key (tenant_id, member_id) references members (tenant_id, id) on delete set null (member_id),
  foreign key (tenant_id, group_id) references groups (tenant_id, id) on delete set null (group_id),
  foreign key (tenant_id, role_id) references roles (tenant_id, id) on delete set null (role_id),
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete set null (application_id),
  foreign key (tenant_id, account_id) references app_accounts (tenant_id, id) on delete set null (account_id),
  foreign key (tenant_id, reviewer_id) references members (tenant_id, id) on delete set null (reviewer_id),
  foreign key (tenant_id, decided_by) references members (tenant_id, id) on delete set null (decided_by),
  foreign key (tenant_id, outcome_by) references members (tenant_id, id) on delete set null (outcome_by)
);
create index on access_review_items (tenant_id, campaign_id, decision);
create index on access_review_items (tenant_id, reviewer_id, decision);
create index on access_review_items (tenant_id, member_id);
create index on access_review_items (tenant_id, group_id);
create index on access_review_items (tenant_id, role_id);
create index on access_review_items (tenant_id, application_id);
create index on access_review_items (tenant_id, account_id);
create index on access_review_items (tenant_id, decided_by);
create index on access_review_items (tenant_id, outcome_by);
create index access_review_items_open_outcome_idx on access_review_items (tenant_id, outcome)
  where outcome in ('to_apply', 'idp_todo', 'app_requested');
select enable_tenant_rls('access_review_items');

-- Storico dei conti per l'auditor: cosa è comparso, sparito o cambiato a ogni import, e le revoche.
create table app_account_events (
  tenant_id uuid not null references tenants(id) on delete cascade,
  id uuid not null default gen_random_uuid(),
  application_id uuid not null,
  account_id uuid,
  account_key text not null,
  import_id uuid,
  item_id uuid,
  event text not null check (event in ('added', 'removed', 'reappeared', 'roles_added', 'roles_removed',
                                       'revoke_requested', 'revoke_verified', 'revoke_done')),
  roles text[] not null default '{}',
  actor_member_id uuid,
  note text not null default '',
  created_at timestamptz not null default now(),
  primary key (tenant_id, id),
  foreign key (tenant_id, application_id) references elements (tenant_id, id) on delete cascade,
  foreign key (tenant_id, account_id) references app_accounts (tenant_id, id) on delete set null (account_id),
  foreign key (tenant_id, import_id) references app_account_imports (tenant_id, id) on delete set null (import_id),
  foreign key (tenant_id, item_id) references access_review_items (tenant_id, id) on delete set null (item_id),
  foreign key (tenant_id, actor_member_id) references members (tenant_id, id) on delete set null (actor_member_id)
);
create index on app_account_events (tenant_id, application_id, created_at desc);
create index on app_account_events (tenant_id, account_id);
create index on app_account_events (tenant_id, import_id);
create index on app_account_events (tenant_id, item_id);
create index on app_account_events (tenant_id, actor_member_id);
select enable_tenant_rls('app_account_events');
