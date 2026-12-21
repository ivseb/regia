-- name: BoardDraft :one
select settings from board_drafts where space_id = sqlc.arg(space_id);

-- name: SaveBoardDraft :exec
insert into board_drafts (tenant_id, space_id, settings, updated_by) values (app_tenant(), sqlc.arg(space_id), sqlc.arg(settings)::jsonb, sqlc.narg(updated_by))
on conflict (tenant_id, space_id) do update set settings = excluded.settings, updated_by = excluded.updated_by, updated_at = now();

-- name: DiscardBoardDraft :exec
delete from board_drafts where space_id = sqlc.arg(space_id);

-- name: SpaceKeyName :one
select key, name from spaces where id = sqlc.arg(id);
