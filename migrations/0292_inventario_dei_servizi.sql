-- Inventario dichiarato dei servizi.
--
-- Un repository infrastrutturale (GitOps, Terraform, un monorepo di deploy) non produce un artefatto: gestisce
-- molti servizi, spesso di terze parti. La sua pipeline dichiara a Regia l'elenco completo dei servizi che
-- gestisce (la «fonte» è il nome dell'inventario). Regia tiene l'elenco allineato: un servizio nuovo compare,
-- uno che non è più dichiarato si archivia da solo, uno che torna si ripristina. archived_by_inventory distingue
-- l'archiviazione automatica da quella fatta a mano: l'inventario ripristina solo ciò che ha archiviato lui.
alter table services add column inventory_source text;
alter table services add column archived_by_inventory boolean not null default false;
create index services_inventario_idx on services (tenant_id, inventory_source) where inventory_source is not null;
