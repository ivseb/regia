-- Le aree del menu di chi ha un ruolo. Nullo: vale la proposta di Regia (internal/platform/rbac/menu_areas.go), così un
-- ruolo nuovo o cambiato la segue da solo; un elenco è la scelta dell'organizzazione, anche vuota.
alter table roles add column menu_areas text[] check (
    menu_areas <@ array['demand', 'projects', 'delivery', 'testing', 'releases', 'grc', 'devsecops', 'documents', 'architecture']);
