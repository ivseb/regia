-- Un ruolo delegabile può essere assegnato dal responsabile di un'unità, nel suo sottoalbero e mai a sé
-- stesso. Di partenza: Editor, Lettore e i compiti dell'unità.
alter table roles add column delegable boolean not null default false;
update roles set delegable = true
  where key in ('editor', 'viewer', 'unit_read', 'unit_delivery', 'unit_business', 'unit_test', 'unit_coordinate');
