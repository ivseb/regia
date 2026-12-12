-- Le capacità del ruolo al posto della chiave (mossa 2).
--
-- Il codice riconosceva alcuni ruoli sugli elementi per chiave fissa (project_manager, pmo, sponsor…): un'organizzazione
-- che chiamava diversamente i suoi ruoli, o ne aggiungeva, non otteneva gli stessi poteri. Ora ogni ruolo dichiara che cosa
-- può fare e il codice guarda la capacità:
--   plans             pianifica il progetto
--   single            un solo titolare per elemento
--   creates_project   crea il progetto dalla richiesta
--   manages_documents gestisce il piano documentale
--   edits_demand      modifica i dati della domanda
--   appointed_by      chi può assegnare il ruolo (chiave di un ruolo, «body:<tipo organo>», «team_lead», «admin»)
--   appoint_by        in quale fase si nomina (solo salvato e mostrato)
-- I valori scritti qui sono ciò che il codice faceva con le chiavi fisse (engine.DefaultRoleCaps): per le organizzazioni
-- esistenti non cambia niente. I ruoli aggiunti dall'organizzazione nascono senza capacità.
alter table stakeholder_roles add column capabilities jsonb not null default '{}';

update stakeholder_roles set capabilities = case key
  when 'project_manager' then '{"plans": true, "single": true, "creates_project": true, "manages_documents": true}'::jsonb
  when 'pmo'             then '{"plans": true, "creates_project": true, "manages_documents": true, "edits_demand": true}'::jsonb
  when 'demand_manager'  then '{"creates_project": true, "edits_demand": true}'::jsonb
  when 'sponsor'         then '{"single": true}'::jsonb
  when 'business_owner'  then '{"single": true}'::jsonb
  when 'program_manager' then '{"single": true}'::jsonb
  end
where key in ('project_manager', 'pmo', 'demand_manager', 'sponsor', 'business_owner', 'program_manager');
