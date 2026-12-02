-- Verifica di usabilità, quarta ondata (4B): aree delegabili nuove (F23).
--
-- I responsabili della configurazione coprono anche conformità, rischi, continuità e
-- documenti. Un responsabile dell'area intera di conformità, rischi o continuità riceve il
-- permesso del modulo (grc.admin, risk.admin, continuity.admin); quello dei documenti
-- gestisce i modelli di pagina di tutti gli spazi.
alter table config_owners drop constraint config_owners_area_check;
alter table config_owners add constraint config_owners_area_check
  check (area in ('processes', 'reviews', 'requirements', 'devsecops', 'approvals', 'portal', 'governance', 'organization',
                  'compliance', 'risks', 'continuity', 'documents'));
