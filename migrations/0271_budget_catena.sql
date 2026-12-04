-- Una catena sola per budget e richiesta (G13). «together»: chi approva il budget approva anche la richiesta,
-- una volta sola; «separate»: due approvazioni distinte. Le organizzazioni nuove partono da «together»;
-- quelle che ci sono già restano come prima («separate»), comprese quelle senza riga delle impostazioni.
alter table finance_settings
  add column approval_mode text not null default 'together' check (approval_mode in ('together', 'separate'));
update finance_settings set approval_mode = 'separate';
insert into finance_settings (tenant_id, approval_mode)
  select t.id, 'separate' from tenants t where not exists (select 1 from finance_settings f where f.tenant_id = t.id);
