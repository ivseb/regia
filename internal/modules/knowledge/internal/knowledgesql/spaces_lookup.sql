-- name: MemberName :one
select display_name from members where id::text = sqlc.arg(member_id);

-- name: FirstSpaceKey :one
select key from spaces where kind = 'knowledge' and not archived order by key limit 1;

-- name: SpaceExists :one
select exists (select 1 from spaces where kind = 'knowledge' and not archived and key = sqlc.arg(key))::bool as present;

-- name: TemplateExists :one
select exists (select 1 from kb_templates where key = sqlc.arg(key) and not archived)::bool as present;
