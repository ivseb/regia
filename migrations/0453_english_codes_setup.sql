-- Codici inglesi per il primo avvio: che cosa è stato applicato (e da dove) e quali passi sono stati rivisti.

alter table setup_applied_models drop constraint setup_applied_models_kind_check;
update setup_applied_models set kind = case kind
    when 'modello' then 'model' when 'processo' then 'process' when 'catalogo' then 'catalog' when 'organo' then 'body' else kind end;
update setup_applied_models set model = case model when 'ripristino' then 'restore' when 'verifica' then 'check' else model end
  where model in ('ripristino', 'verifica');
alter table setup_applied_models add constraint setup_applied_models_kind_check check (kind in ('model', 'process', 'catalog', 'body'));

alter table setup_reviewed_steps drop constraint setup_reviewed_steps_step_check;
update setup_reviewed_steps set step = case step
    when 'spazi' then 'spaces' when 'processo' then 'process' when 'valutazioni' then 'assessments' when 'organi' then 'bodies' else step end;
alter table setup_reviewed_steps add constraint setup_reviewed_steps_step_check check (step in ('spaces', 'process', 'assessments', 'bodies'));
