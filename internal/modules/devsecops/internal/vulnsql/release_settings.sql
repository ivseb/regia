-- name: ReleaseSettings :one
select close_on_keywords, cert_sections, updated_at from devsecops_release_settings;

-- name: SpaceCloseFlags :many
select sp.key, sp.name, c.close_on_keywords from devsecops_space_close c
join spaces sp on sp.tenant_id = c.tenant_id and sp.id = c.space_id order by sp.key;

-- name: SaveReleaseSettings :exec
insert into devsecops_release_settings (tenant_id, close_on_keywords, cert_sections, updated_by, updated_at)
values (app_tenant(), sqlc.arg(close_on_keywords), sqlc.arg(cert_sections), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set close_on_keywords = excluded.close_on_keywords, cert_sections = excluded.cert_sections,
updated_by = excluded.updated_by, updated_at = now();

-- name: ClearSpaceCloseFlags :exec
delete from devsecops_space_close;

-- name: SetSpaceCloseFlag :execrows
insert into devsecops_space_close (tenant_id, space_id, close_on_keywords)
select app_tenant(), id, sqlc.arg(close_on_keywords) from spaces where lower(key) = lower(sqlc.arg(key)::text)
on conflict (tenant_id, space_id) do update set close_on_keywords = excluded.close_on_keywords, updated_at = now();

-- name: CloseOnKeywordsEnabled :one
select coalesce((select close_on_keywords from devsecops_space_close where space_id = sqlc.arg(space_id)),
  (select close_on_keywords from devsecops_release_settings), false)::bool;

-- name: DoneTransitionCategory :one
select coalesce(o.category, '')::text from options o join options cur on cur.tenant_id = o.tenant_id and cur.option_set_id = o.option_set_id
where cur.id = sqlc.narg(current_state_id) and lower(o.name) = lower(sqlc.arg(name)::text) order by o.archived, o.ordinal limit 1;
