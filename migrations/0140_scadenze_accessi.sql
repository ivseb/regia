-- Scadenze degli accessi (docs/sviluppo/revisione-accessi.md). Il membro aveva già access_until
-- (applicata al login e a ogni richiesta da account_memberships), ma nessuno la poteva impostare.
-- Ora si imposta, e scadono anche un ruolo dato a una persona e un'appartenenza manuale a un gruppo:
-- li toglie il giro periodico (internal/modules/access), con l'audit «access.expired».
-- Chi ha impostato la scadenza riceve il promemoria, insieme alla persona.

alter table members
  add column access_until_set_by uuid,
  add column access_until_reminded_at timestamptz,
  add constraint members_access_until_set_by_fk foreign key (tenant_id, access_until_set_by)
    references members (tenant_id, id) on delete set null (access_until_set_by);
create index members_access_until_idx on members (tenant_id, access_until) where access_until is not null;
create index on members (tenant_id, access_until_set_by);

alter table role_assignments
  add column expires_at timestamptz,
  add column expiry_set_by uuid,
  add column expiry_reminded_at timestamptz,
  add constraint role_assignments_expiry_set_by_fk foreign key (tenant_id, expiry_set_by)
    references members (tenant_id, id) on delete set null (expiry_set_by);
create index role_assignments_expires_idx on role_assignments (tenant_id, expires_at) where expires_at is not null;
create index on role_assignments (tenant_id, expiry_set_by);

alter table group_members
  add column expires_at timestamptz,
  add column expiry_set_by uuid,
  add column expiry_reminded_at timestamptz,
  add constraint group_members_expiry_set_by_fk foreign key (tenant_id, expiry_set_by)
    references members (tenant_id, id) on delete set null (expiry_set_by);
create index group_members_expires_idx on group_members (tenant_id, expires_at) where expires_at is not null;
create index on group_members (tenant_id, expiry_set_by);
