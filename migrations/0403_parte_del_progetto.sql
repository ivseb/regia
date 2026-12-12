-- La parte del progetto (work package) come strumento di chi la segue.
--
-- Chi coordina il progetto lo divide in parti, una per area toccata; ogni area segue la sua. Fin qui chi seguiva
-- una parte poteva solo aggiornarne avanzamento e date. Ora:
--   - la capacità «plans_part» dice quali ruoli pianificano la parte su cui sono nominati (attività, milestone,
--     dipendenze, stima): di partenza il referente del team e il PM d'area;
--   - la parte ha la sua stima di costo (la scrive chi la segue) e la sua quota di budget (la assegna chi coordina).
alter table ext_work_package add column estimate_cost_cents bigint check (estimate_cost_cents >= 0);
alter table ext_work_package add column budget_cents bigint check (budget_cents >= 0);

-- I ruoli che hanno già le capacità scritte (JSON non vuoto) ricevono la nuova; gli altri la prendono dai predefiniti.
update stakeholder_roles set capabilities = capabilities || '{"plans_part": true}'::jsonb
 where key in ('team_lead', 'area_pm') and capabilities <> '{}'::jsonb and not capabilities ? 'plans_part';
