-- name: KeepItalianTypeLabels :exec
update element_types
set labels = labels || jsonb_build_object('it', jsonb_build_object('name', name, 'plural', coalesce(plural_name, name)))
where is_system and not labels ? 'it' and name = any(sqlc.arg(italian)::text[]);

-- name: TranslateTypeNames :exec
update element_types t set name = d.en
from unnest(sqlc.arg(italian)::text[], sqlc.arg(english)::text[]) d(it, en) where t.is_system and t.name = d.it;

-- name: TranslateTypePluralNames :exec
update element_types t set plural_name = d.en
from unnest(sqlc.arg(italian)::text[], sqlc.arg(english)::text[]) d(it, en) where t.is_system and t.plural_name = d.it;

-- name: LabelOptionsInEnglish :exec
update options o set labels = o.labels || jsonb_build_object('en', d.en)
from unnest(sqlc.arg(italian)::text[], sqlc.arg(english)::text[]) d(it, en)
where o.name = d.it and d.en <> d.it and not o.labels ? 'en';
