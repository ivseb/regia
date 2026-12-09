-- Ondata 3, passo 0: il change autorizzato in Regia basta al gate, anche senza richiesta di demand.
-- changes resta l'anagrafica dei numeri (anche esterni); element_id lo lega al suo elemento con processo
-- (tipo «change»). L'autorizzazione la scrivono solo il processo del change e i modelli standard:
-- nessuna API permette di segnarla a mano.
alter table changes
  add column element_id uuid,
  add column authorized_at timestamptz,
  add column authorized_by uuid,
  add column authorized_via text check (authorized_via in ('standard', 'responsabile', 'cab', 'cab_ristretto', 'esterno')),
  add column authorization_ref text check (authorization_ref is null or length(authorization_ref) <= 200),
  add constraint changes_element_fk foreign key (tenant_id, element_id) references elements (tenant_id, id) on delete set null (element_id),
  add constraint changes_authorized_by_fk foreign key (tenant_id, authorized_by) references members (tenant_id, id) on delete set null (authorized_by),
  add constraint changes_authorized_via check ((authorized_at is null) = (authorized_via is null));
create unique index changes_element_uq on changes (tenant_id, element_id) where element_id is not null;
