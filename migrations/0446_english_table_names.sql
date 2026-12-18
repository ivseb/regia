-- Nomi inglesi per le ultime tabelle con il nome in italiano, con i loro indici e vincoli. I valori
-- dentro le tabelle (tipi di applicazione, passi, ruoli dell'ambiente di prova) non cambiano qui.
do $$
declare
  r record;
  o record;
begin
  for r in select * from (values
    ('ambiente_prova_promozioni', 'sandbox_promotions'),
    ('ambiente_prova', 'sandbox_links'),
    ('avvio_applicazioni', 'setup_applied_models'),
    ('avvio_passi_rivisti', 'setup_reviewed_steps'),
    ('avvio_incarichi', 'setup_assignments'),
    ('avvio_guida', 'setup_guide'),
    ('avvio_stato', 'setup_state'),
    ('tenant_norme', 'tenant_regulations')
  ) as t(old_name, new_name)
  loop
    execute format('alter table %I rename to %I', r.old_name, r.new_name);
    for o in select conname from pg_constraint
             where conrelid = r.new_name::regclass and conname like r.old_name || '\_%'
    loop
      execute format('alter table %I rename constraint %I to %I', r.new_name, o.conname,
                     r.new_name || substr(o.conname, length(r.old_name) + 1));
    end loop;
    for o in select c.relname from pg_index i join pg_class c on c.oid = i.indexrelid
             where i.indrelid = r.new_name::regclass and c.relname like r.old_name || '\_%'
    loop
      execute format('alter index %I rename to %I', o.relname, r.new_name || substr(o.relname, length(r.old_name) + 1));
    end loop;
  end loop;
end $$;
