-- Gli ordinamenti delle liste seguono ciò che si legge a schermo. Il database confronta i testi byte per byte: senza una
-- forma comune «eCommerce» finirebbe dopo «Zeta» ed «Èlite» dopo tutti gli altri. Solo funzioni immutabili, così
-- l'espressione può stare in un indice.
create function text_sort_key(p text) returns text
    language sql immutable parallel safe
    as $$ select translate(lower(p),
      'ÀÁÂÃÄÅàáâãäåÈÉÊËèéêëÌÍÎÏìíîïÒÓÔÕÖØòóôõöøÙÚÛÜùúûüÇçÑñÝýÿ',
      'aaaaaaaaaaaaeeeeeeeeiiiiiiiioooooooooooouuuuuuuuccnnyyy') $$;

-- Ordinamento per titolo, per chiave (prefisso e poi numero: WP-2 prima di WP-11, anche tra spazi diversi) e per numero
-- della chiave. Le stesse espressioni sono in internal/engine/search/query_sort.go.
create index elements_live_title_key_idx on elements (tenant_id, text_sort_key(title), id)
    where deleted_at is null and not is_draft;
create index elements_live_ref_idx on elements
    (tenant_id, (split_part(ref, '-', 1) || ' ' || lpad(split_part(ref, '-', 2), 18, '0')), id)
    where deleted_at is null and not is_draft;
create index elements_live_ref_number_idx on elements (tenant_id, ((split_part(ref, '-', 2))::bigint), id)
    where deleted_at is null and not is_draft;

-- Titolo e numero si ordinano con gli indici qui sopra: questi due non li usa più nessuna query.
drop index elements_live_title_idx;
drop index elements_live_number_idx;
