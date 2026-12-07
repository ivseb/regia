-- Pubblicato e installato sono due fatti diversi.
--
-- Finora ogni rilascio stava in un ambiente: una Release letta da GitHub, GitLab o Gitea, che non dice dove
-- è stata installata, finiva in «prod» e creava un deploy riuscito. Un'applicazione mai installata risultava
-- così in produzione. Ora un rilascio può non avere ambiente: è una versione pubblicata. Dove gira lo dicono
-- solo i deploy (pipeline, GitOps, inventario, Deployments) o un ambiente indicato in modo esplicito.

-- ---------------------------------------------------------------------
-- 1. Rilasci senza ambiente: uno per servizio e versione
-- ---------------------------------------------------------------------
alter table releases alter column environment_id drop not null;
create unique index releases_pubblicati_uq on releases (tenant_id, service_id, lower(version)) where environment_id is null;

-- Dove è arrivato un rilascio: nel suo ambiente, se lo dichiara; altrimenti in ogni ambiente dove la sua
-- versione ha avuto un deploy riuscito, dal primo. Con i permessi di chi legge (vale la RLS delle tabelle).
create view release_arrivals with (security_invoker = true) as
  select r.tenant_id, r.id as release_id, r.service_id, r.version, r.environment_id, r.released_at as arrived_at
  from releases r where r.environment_id is not null
  union all
  select r.tenant_id, r.id, r.service_id, r.version, d.environment_id, min(d.started_at)
  from releases r
  join deployments d on d.tenant_id = r.tenant_id and d.service_id = r.service_id
   and lower(d.version) = lower(r.version) and d.status = 'succeeded'
  where r.environment_id is null
  group by r.tenant_id, r.id, r.service_id, r.version, d.environment_id;
grant select on release_arrivals to mytrack_app;

-- ---------------------------------------------------------------------
-- 2. I rilasci letti dai connettori a cui Regia aveva dato un ambiente da sola
-- ---------------------------------------------------------------------
-- Sono quelli dei repository collegati il cui profilo non legge un registro di rilascio e la cui integrazione
-- non indica un ambiente: nessuno ha detto dove sono stati installati. Si riconoscono dall'indirizzo della
-- Release; chi dichiara change, approvazione o artefatto viene dalla pipeline e resta com'è. Resta com'è anche
-- ogni rilascio inviato almeno una volta con un token (lo dice l'audit): lì l'ambiente l'ha scritto la pipeline.
create temporary table rilasci_dedotti on commit drop as
select distinct on (r.tenant_id, r.service_id, lower(r.version)) r.tenant_id, r.id
from releases r
join services s on s.tenant_id = r.tenant_id and s.id = r.service_id
join connector_repositories cr on cr.tenant_id = s.tenant_id and lower(cr.service_name) = lower(s.name)
join integrations i on i.tenant_id = cr.tenant_id and i.id = cr.integration_id and i.kind in ('github', 'gitlab', 'gitea')
left join pipeline_profiles p on p.tenant_id = i.tenant_id and p.id::text = i.config ->> 'profile_id'
left join pipeline_profile_versions v on v.tenant_id = p.tenant_id and v.profile_id = p.id and v.version = p.current_version
where cr.html_url <> '' and starts_with(lower(r.release_url), lower(rtrim(cr.html_url, '/')) || '/')
  and coalesce(i.config ->> 'release_environment', '') = ''
  and jsonb_typeof(v.definition -> 'release' -> 'record') is distinct from 'object'
  and r.change_id is null and r.change_number is null and r.approved_at is null and r.approved_by is null
  and r.image is null and r.digest is null
  and not exists (select 1 from audit_log a where a.tenant_id = r.tenant_id and a.entity_type = 'release' and a.entity_id = r.id
                  and a.action = 'devsecops.release' and (a.payload ? 'api_token' or a.payload ? 'oauth_grant'))
order by r.tenant_id, r.service_id, lower(r.version), r.released_at, r.id;

-- Solo il deploy creato dal rilascio: quelli dichiarati da pipeline, GitOps o Deployments restano.
delete from deployments d using rilasci_dedotti x
where d.tenant_id = x.tenant_id and d.release_id = x.id and d.source = 'release';
update releases r set environment_id = null, updated_at = now()
from rilasci_dedotti x where r.tenant_id = x.tenant_id and r.id = x.id;

-- I profili salvati avevano «prod» scritto dal modello di partenza, non da una scelta: senza un registro di
-- rilascio si toglie, altrimenti la prossima lettura rimetterebbe tutto in produzione. Chi pubblica
-- direttamente in un ambiente lo indica nel profilo o nell'integrazione.
update pipeline_profile_versions v set definition = v.definition #- '{release,environment}'
from pipeline_profiles p
where p.tenant_id = v.tenant_id and p.id = v.profile_id and p.current_version = v.version
  and v.definition -> 'release' ->> 'environment' = 'prod'
  and jsonb_typeof(v.definition -> 'release' -> 'record') is distinct from 'object';

-- ---------------------------------------------------------------------
-- 3. La fase dell'applicazione: «Attiva», non «In produzione»
-- ---------------------------------------------------------------------
-- Ogni applicazione del catalogo nasceva «In produzione», anche se non gira da nessuna parte. La fase dice a
-- che punto è la sua vita; dove gira si legge dai deploy. Si rinomina solo la fase del pacchetto di partenza,
-- e solo se l'organizzazione non ne ha già una che si chiama «Attiva».
update options o set name = 'Attiva', labels = case when o.labels ? 'en' then o.labels || '{"en": "Active"}' else o.labels end
from option_sets s
where o.option_set_id = s.id and o.tenant_id = s.tenant_id and o.name = 'In produzione'
  and exists (select 1 from element_types t where t.tenant_id = s.tenant_id and t.state_set_id = s.id and t.key = 'application')
  and exists (select 1 from process_definitions d where d.tenant_id = s.tenant_id and d.key = 'application_standard')
  and not exists (select 1 from options a where a.tenant_id = s.tenant_id and a.option_set_id = s.id and lower(a.name) = 'attiva');

-- Le versioni pubblicate sono immutabili: il trigger si sospende per questo solo aggiornamento (come 0275).
alter table process_versions disable trigger process_versions_immutable;
update process_versions v set definition = replace(replace(v.definition::text, '"In produzione"', '"Attiva"'), '"Porta in produzione"', '"Rendi attiva"')::jsonb
where v.process_id in (select d.id from process_definitions d where d.key = 'application_standard' and d.tenant_id = v.tenant_id)
  and v.definition -> 'phases' @> '[{"name": "In produzione"}]' and not v.definition -> 'phases' @> '[{"name": "Attiva"}]'
  and exists (select 1 from options o join element_types t on t.tenant_id = o.tenant_id and t.state_set_id = o.option_set_id
              where o.tenant_id = v.tenant_id and t.key = 'application' and o.name = 'Attiva');
alter table process_versions enable trigger process_versions_immutable;
