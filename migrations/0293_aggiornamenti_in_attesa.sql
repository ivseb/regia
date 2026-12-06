-- Aggiornamenti delle dipendenze trovati dal robot ma senza pull request: con
-- dependencyDashboardApproval Renovate li elenca nel suo cruscotto (un'issue) e apre la proposta
-- solo quando qualcuno spunta la casella. pending_approval = trovato, in attesa di approvazione;
-- open = c'è la pull request aperta (il solo stato che esisteva).

alter table dependency_updates
  add column state text not null default 'open' check (state in ('open','pending_approval'));
