-- Applicazioni di terze parti.
--
-- Il catalogo contiene anche software che non scriviamo noi (Gitea, Traefik, Frigate...) ma che gestiamo: lo
-- dichiara l'inventario dei servizi di un repository infrastrutturale. L'origine distingue le applicazioni
-- sviluppate in casa da quelle di terze parti, così le viste le etichettano e si possono isolare o nascondere.
-- inventory_source è il nome dell'inventario che ha creato l'applicazione: solo di quelle l'inventario cura il
-- ciclo di vita (ritirata quando non ha più servizi attivi, di nuovo in esercizio quando un servizio torna).
alter table ext_application add column origin text not null default 'internal' check (origin in ('internal', 'third_party'));
alter table ext_application add column inventory_source text;
create index ext_application_origine_idx on ext_application (tenant_id, origin) where origin <> 'internal';
create index ext_application_inventario_idx on ext_application (tenant_id, inventory_source) where inventory_source is not null;
