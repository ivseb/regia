-- name: ElementRefVisible :one
select exists (
    select 1 from elements e
    where e.ref in ($1, upper($1)) and e.deleted_at is null and not e.is_draft
      and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
);
