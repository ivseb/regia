-- Il campo «Tipo di intervento» nasce nel progetto (Nuovo, Evolutivo maggiore, Evolutivo minore, Correttivo) e il
-- change aggiungeva «Evolutivo», che duplica le due opzioni «Evolutivo maggiore» e «Evolutivo minore». Dove le
-- opzioni del progetto ci sono, «Evolutivo» si archivia: non si cancella niente (i valori già scritti restano
-- leggibili) e l'opzione non si propone più nelle scelte. Si può riattivare dalla configurazione dei campi.
update options o set archived = true
where o.name = 'Evolutivo' and not o.archived
  and exists (select 1 from field_defs f where f.tenant_id = o.tenant_id and f.option_set_id = o.option_set_id and f.key = 'tipo_intervento')
  and exists (select 1 from options m where m.tenant_id = o.tenant_id and m.option_set_id = o.option_set_id and m.name = 'Evolutivo maggiore' and not m.archived);
