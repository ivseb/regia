-- Ambienti e rami governati (passo «Ambienti e rami» di Prepara): ogni ambiente ha un tipo, può
-- essere ignorato (non è un ambiente applicativo, per esempio il sito del repository) e ha degli
-- alias con cui i deploy lo riconoscono. I rami duraturi (develop, release/*) si mostrano nella
-- matrice; gli altri no. Un'analisi può dire in quale ambiente gira la versione analizzata.
alter table environments
  add column kind text not null default '' check (kind in ('', 'development', 'integration', 'testing', 'preproduction', 'production')),
  add column ignored boolean not null default false,
  add column aliases text[] not null default '{}';
update environments set kind = case
    when is_production then 'production'
    when lower(name) in ('dev', 'development', 'sviluppo', 'alpha') then 'development'
    when lower(name) in ('int', 'integration', 'integrazione') then 'integration'
    when lower(name) in ('test', 'qa', 'collaudo', 'uat', 'staging', 'stage') then 'testing'
    when lower(name) in ('pre', 'preprod', 'pre-prod', 'preproduzione', 'beta') then 'preproduction'
    else '' end;
update environments set ignored = true where lower(name) = 'github-pages';
alter table devsecops_settings add column durable_branches text[];
alter table vuln_reports add column environment text not null default '';
