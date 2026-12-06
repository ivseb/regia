-- Azione consentita «Aggiornamenti con Renovate» (tipo renovate): Regia avvia un workflow del
-- repository che agisce sul cruscotto di Renovate (cerca aggiornamenti, oppure spunta la casella di
-- un aggiornamento in attesa di approvazione). Regia non scrive nel repository.
alter table ops_actions drop constraint ops_actions_kind_check;
alter table ops_actions add constraint ops_actions_kind_check check (kind in ('rescan','prepare_fix','renovate'));
alter table ops_requests drop constraint ops_requests_kind_check;
alter table ops_requests add constraint ops_requests_kind_check check (kind in ('rescan','prepare_fix','renovate'));

-- L'aggiornamento per cui si è chiesta la proposta (facoltativo: «cerca aggiornamenti» non ne ha).
alter table ops_requests add column dependency_update_id uuid;
alter table ops_requests add foreign key (tenant_id, dependency_update_id)
  references dependency_updates (tenant_id, id) on delete set null (dependency_update_id);
create index on ops_requests (tenant_id, dependency_update_id) where dependency_update_id is not null;
