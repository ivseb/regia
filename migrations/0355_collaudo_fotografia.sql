-- C24 (valutazione di usabilità, 10/12/2026): la pagina di firma del collaudo mostrava i dati di adesso, non
-- quelli della richiesta. Alla richiesta si fotografano casi, difetti aperti e criteri di uscita; la firma
-- legge la fotografia e avvisa se da allora i dati sono cambiati.
alter table test_sets add column acceptance_snapshot jsonb;
alter table test_sets add column acceptance_snapshot_at timestamptz;
