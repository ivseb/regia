-- «Inizia da qui» è una pagina sola con un solo elenco: ogni passo si può confermare o mettere da parte, e la scelta di
-- partenza («parto da vuoto») e la prova finale si ricordano come passi. I valori di prima restano validi: le conferme
-- già date non si perdono.
alter table setup_reviewed_steps drop constraint setup_reviewed_steps_step_check;
alter table setup_reviewed_steps add constraint setup_reviewed_steps_step_check
  check (step in ('spaces', 'process', 'assessments', 'bodies', 'start', 'modules', 'people', 'team', 'budget', 'regulations', 'code', 'trial'));
