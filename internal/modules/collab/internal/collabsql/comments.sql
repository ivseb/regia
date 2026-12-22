-- name: CommentsOfElement :many
select c.id::text as id, c.element_id::text as element_id, case when true then c.author_id::text end as author_id,
	coalesce(m.display_name, case when c.author_id is null and c.body->>'rule' is not null then 'Regia (automazione)' else 'Utente rimosso' end)::text as author_name,
	c.body_text, c.body, c.created_at, c.edited_at
from comments c left join members m on m.tenant_id = c.tenant_id and m.id = c.author_id
where c.element_id = sqlc.arg(element_id)::uuid and c.deleted_at is null
order by c.created_at, c.id limit 1000;

-- name: CommentByID :one
select c.id::text as id, c.element_id::text as element_id, case when true then c.author_id::text end as author_id,
	coalesce(m.display_name, case when c.author_id is null and c.body->>'rule' is not null then 'Regia (automazione)' else 'Utente rimosso' end)::text as author_name,
	c.body_text, c.body, c.created_at, c.edited_at,
	case when true then (select e.unit_id from elements e where e.id = c.element_id)::text end as unit_id
from comments c left join members m on m.tenant_id = c.tenant_id and m.id = c.author_id
where c.id = sqlc.arg(id)::uuid and c.deleted_at is null;

-- name: InsertComment :exec
insert into comments (tenant_id, id, element_id, author_id, body, body_text)
values (app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(element_id)::uuid, sqlc.arg(author_id)::uuid, sqlc.arg(body)::jsonb, sqlc.arg(body_text)::text);

-- name: UpdateComment :exec
update comments set body = sqlc.arg(body)::jsonb, body_text = sqlc.arg(body_text)::text, edited_at = now() where id = sqlc.arg(id)::uuid;

-- name: DeleteComment :exec
update comments set deleted_at = now() where id = sqlc.arg(id)::uuid;

-- name: LockComment :one
select element_id::text as element_id from comments where id = sqlc.arg(id)::uuid and deleted_at is null for update;

-- name: MembersNamed :many
select id::text as id, display_name, lower(display_name)::text as lower_name from members
where status = 'active' and lower(display_name) = any(sqlc.arg(names)::text[]) order by display_name, id;
