-- name: ElementRefVisible :one
select exists (
    select 1 from elements e
    where e.ref in ($1, upper($1)) and e.deleted_at is null and not e.is_draft
      and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
);

-- name: CurrentView :one
-- Chi guarda e che cosa ha messo a fuoco in questa transazione.
select coalesce(current_setting('app.viewer', true), '')::text as viewer, coalesce(current_setting('app.scope_focus', true), '')::text as focus;

-- name: SetView :exec
select set_config('app.viewer', sqlc.arg(viewer)::text, true), set_config('app.scope_focus', sqlc.arg(focus)::text, true);
