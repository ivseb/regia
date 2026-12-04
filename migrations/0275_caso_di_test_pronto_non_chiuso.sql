-- «Pronto» di un caso di test vuol dire «pronto per essere eseguito», non «chiuso» (simulazione Voltaria, F72).
-- Era una fase finale («done»): la pagina diceva «È chiuso: per modificarlo riaprilo» e segnava «Chiusa il».
-- Ora è «in corso»: il caso resta modificabile. Le fasi finali restano «Obsoleto» (annullata) per chi non serve più.

-- Le fasi già create nelle organizzazioni.
update options o set category = 'in_progress'
from option_sets s
where o.option_set_id = s.id and o.tenant_id = s.tenant_id and lower(o.name) = 'pronto' and o.category = 'done'
  and exists (select 1 from element_types t where t.tenant_id = s.tenant_id and t.state_set_id = s.id and t.key = 'test_case');

-- I casi che oggi stanno in «Pronto» non risultano più chiusi.
update elements e set resolved_at = null
from element_types t, options o
where e.tenant_id = t.tenant_id and e.type_id = t.id and t.key = 'test_case'
  and o.tenant_id = e.tenant_id and o.id = e.state_id and lower(o.name) = 'pronto' and e.resolved_at is not null;

-- La definizione pubblicata del processo, perché una nuova pubblicazione non riporti la fase a «done».
-- Le versioni pubblicate sono immutabili: il trigger si sospende per questo solo aggiornamento.
alter table process_versions disable trigger process_versions_immutable;
update process_versions v set definition = jsonb_set(v.definition, '{phases}', (
    select jsonb_agg(case when p.ph ->> 'name' = 'Pronto' and p.ph ->> 'category' = 'done' then jsonb_set(p.ph, '{category}', '"in_progress"') else p.ph end order by p.ord)
    from jsonb_array_elements(v.definition -> 'phases') with ordinality as p(ph, ord)))
where v.process_id in (select d.id from process_definitions d where d.key = 'test_case_standard')
  and v.definition -> 'phases' @> '[{"name": "Pronto", "category": "done"}]';
alter table process_versions enable trigger process_versions_immutable;
