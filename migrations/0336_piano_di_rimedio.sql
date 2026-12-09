-- Piano di rimedio (C12): un'eccezione sulla vulnerabilita' che invece di accettare il rischio e basta si impegna a
-- tappe con una scadenza ciascuna. Resta una riga di vuln_exceptions (numero EV-n, stessa approvazione, stesso
-- rinnovo); cambia il tipo e si aggiungono le tappe.
alter table vuln_exceptions
  add column kind text not null default 'eccezione',
  add constraint vuln_exceptions_kind_ck check (kind in ('eccezione','piano_rimedio'));

create table vuln_remediation_steps (
  tenant_id uuid not null,
  id uuid not null default gen_random_uuid(),
  exception_id uuid not null,
  ordinal integer not null,
  action text not null,
  due date not null,
  owner_id uuid,
  done boolean not null default false,
  done_by uuid,
  done_at timestamptz,
  note text not null default '',
  -- Quando e' partito l'avviso di tappa in ritardo: una volta sola per tappa.
  late_notice_at timestamptz,
  primary key (tenant_id, id),
  constraint vuln_remediation_steps_action_len check (length(action) between 1 and 500),
  constraint vuln_remediation_steps_note_len check (length(note) <= 2000),
  constraint vuln_remediation_steps_ordinal_pos check (ordinal >= 1),
  foreign key (tenant_id, exception_id) references vuln_exceptions (tenant_id, id) on delete cascade,
  foreign key (tenant_id, owner_id) references members (tenant_id, id) on delete set null (owner_id),
  foreign key (tenant_id, done_by) references members (tenant_id, id) on delete set null (done_by)
);
create unique index vuln_remediation_steps_ordinal_uq on vuln_remediation_steps (tenant_id, exception_id, ordinal);
create index on vuln_remediation_steps (tenant_id, owner_id);
create index on vuln_remediation_steps (tenant_id, done_by);
create index vuln_remediation_steps_late_idx on vuln_remediation_steps (tenant_id, due) where not done;
select enable_tenant_rls('vuln_remediation_steps');
