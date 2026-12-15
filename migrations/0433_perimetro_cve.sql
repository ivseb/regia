-- Il profilo esistente comprende già la vista Ambienti. Nessun effetto sulle organizzazioni senza profilo.
alter table cve_profiles add column features text[] not null default array['inventory']::text[];
