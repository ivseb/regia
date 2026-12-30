-- Il controllo «serve il budget approvato» mandava in Finanza, ma il budget si scrive nella pagina della richiesta. Cambia
-- solo la frase di serie, dove nessuno l'ha riscritta: le frasi dell'organizzazione restano come sono. Valgono tutte le
-- versioni, perché le richieste già aperte seguono la loro.
create or replace function pg_temp.budget_gate_message(def jsonb) returns jsonb language sql immutable as $$
  select replace(replace(def::text,
    '"serve il budget approvato prima di chiedere l''approvazione: preparalo in Finanza e fallo approvare"',
    '"serve il budget approvato: scrivilo in «Budget e costi» di questa richiesta e fallo approvare"'),
    '"an approved budget is needed before asking for approval: prepare it in Finance and get it approved"',
    '"an approved budget is needed: write it in “Budget and costs” of this request and get it approved"')::jsonb
$$;

alter table process_versions disable trigger process_versions_immutable;
update process_versions set definition = pg_temp.budget_gate_message(definition)
 where definition is distinct from pg_temp.budget_gate_message(definition);
alter table process_versions enable trigger process_versions_immutable;

update workflows set definition = pg_temp.budget_gate_message(definition)
 where definition is distinct from pg_temp.budget_gate_message(definition);
