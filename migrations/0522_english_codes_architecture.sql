-- Codici inglesi per i tipi di dati delle applicazioni e la classificazione dei dati delle dipendenze:
--   - ext_application.data_classification nella forma guidata («personali, finanziari» diventa
--     «personal, financial»: personali → personal, particolari → special, giudiziari → judicial,
--     finanziari → financial, credenziali → credentials, aziendali → company_only, nessuno → none);
--     un testo libero di prima (non tutte le voci riconosciute) resta com'è;
--   - l'attributo «classification» delle relazioni (pubblici → public, interni → internal,
--     riservati → confidential, personali → personal, particolari → special) e i valori proposti
--     nello schema degli attributi dei tipi di relazione.
-- Le condizioni salvate con le parole italiane continuano a valere: il fatto porta anche quelle.

drop table if exists pg_temp.data_kind_map;
create temporary table data_kind_map (it text primary key, en text not null) on commit drop;
insert into data_kind_map values
  ('personali', 'personal'), ('particolari', 'special'), ('giudiziari', 'judicial'), ('finanziari', 'financial'),
  ('credenziali', 'credentials'), ('aziendali', 'company_only'), ('nessuno', 'none');

drop table if exists pg_temp.data_class_map;
create temporary table data_class_map (it text primary key, en text not null) on commit drop;
insert into data_class_map values
  ('pubblici', 'public'), ('interni', 'internal'), ('riservati', 'confidential'), ('personali', 'personal'), ('particolari', 'special');

-- Il valore guidato tradotto, oppure null se una voce non è una chiave italiana.
create or replace function pg_temp.data_kinds_en(v text) returns text language sql stable as $$
  select case when count(*) = count(m.en) then string_agg(m.en, ', ' order by p.n) end
    from unnest(string_to_array(v, ', ')) with ordinality p(part, n)
    left join data_kind_map m on m.it = p.part
$$;

update ext_application set data_classification = pg_temp.data_kinds_en(data_classification)
 where data_classification is not null and data_classification <> '' and pg_temp.data_kinds_en(data_classification) is not null;

update relations r set attrs = jsonb_set(r.attrs, '{classification}', to_jsonb(m.en))
  from data_class_map m
 where jsonb_typeof(r.attrs) = 'object' and r.attrs ->> 'classification' = m.it;

-- Schema degli attributi: i valori proposti per «classification».
update relation_types
   set attrs_schema = jsonb_set(attrs_schema, '{fields}', (
         select jsonb_agg(case when f ->> 'key' = 'classification' and jsonb_typeof(f -> 'values') = 'array'
                               then jsonb_set(f, '{values}', (select jsonb_agg(coalesce(to_jsonb(m.en), v) order by n)
                                                                from jsonb_array_elements(f -> 'values') with ordinality t(v, n)
                                                                left join data_class_map m on m.it = v #>> '{}'))
                               else f end order by i)
           from jsonb_array_elements(attrs_schema -> 'fields') with ordinality u(f, i)))
 where jsonb_typeof(attrs_schema -> 'fields') = 'array'
   and exists (select 1 from jsonb_array_elements(attrs_schema -> 'fields') f
                where f ->> 'key' = 'classification' and jsonb_typeof(f -> 'values') = 'array'
                  and exists (select 1 from jsonb_array_elements_text(f -> 'values') v join data_class_map m on m.it = v));
