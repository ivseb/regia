-- Una configurazione identifica una prova distinta. I dati precedenti
-- appartengono alla configurazione standard, che resta il comportamento di default.
alter table test_set_items add column variant text not null default '' check (length(variant) <= 240);
create unique index test_set_items_variant_uq
  on test_set_items (tenant_id, test_set_id, test_case_id, variant) where test_case_id is not null;
drop index test_set_items_case_uq;
alter table test_runs add column variant text not null default '' check (length(variant) <= 240);
