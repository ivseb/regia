-- name: FindingExtras :many
-- Ciò che un rilievo porta in più secondo il tipo; solo quelli che hanno qualcosa da dire.
select f.id::text as id, coalesce(f.validity, '')::text as validity, coalesce(f.base_image, '')::text as base_image, f.details
from findings f where f.id = any(sqlc.arg(ids)::uuid[]) and (f.validity is not null or f.base_image is not null or f.details <> '{}'::jsonb);

-- name: SetBaseImages :exec
-- L'immagine di base e i file che la usano, per le vulnerabilità appena scritte; tocca solo ciò che cambia.
update findings f set base_image = nullif(t.image, ''), details = (f.details - 'image_files' - 'tool_state') || t.details::jsonb
from (select unnest(sqlc.arg(fingerprints)::text[]) as fp, unnest(sqlc.arg(images)::text[]) as image, unnest(sqlc.arg(details)::text[]) as details) t
where f.tenant_id = app_tenant() and f.fingerprint = t.fp
  and (f.base_image is distinct from nullif(t.image, '') or f.details is distinct from (f.details - 'image_files' - 'tool_state') || t.details::jsonb);
