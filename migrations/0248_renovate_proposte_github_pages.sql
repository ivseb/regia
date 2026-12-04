-- Le pull request della configurazione di Renovate proposte da Regia: la sincronizzazione dei
-- connettori dice quando non sono più aperte (closed_at). Unita o chiusa si capisce dal file del
-- repository, che la stessa sincronizzazione rilegge a ogni cambio del ramo principale.
alter table renovate_proposals add column closed_at timestamptz;

-- GitHub Pages: il connettore GitHub leggeva anche i deployment dell'ambiente «github-pages», che
-- sono la pubblicazione del sito del repository e non un ambiente dell'applicazione. Ora li salta;
-- qui si tolgono quelli già letti e l'ambiente, se non ha altro.
delete from deployments d using environments e
 where e.tenant_id = d.tenant_id and e.id = d.environment_id and lower(e.name) = 'github-pages' and d.external_ref like 'github:deployment:%';
delete from environments e
 where lower(e.name) = 'github-pages'
   and not exists (select 1 from deployments d where d.tenant_id = e.tenant_id and d.environment_id = e.id)
   and not exists (select 1 from releases r where r.tenant_id = e.tenant_id and r.environment_id = e.id);
