-- name: PageShares :many
select s.id::text as id, (case when s.member_id is null then 'group' else 'member' end)::text as kind,
	coalesce(s.member_id, s.group_id)::text as target_id, coalesce(m.display_name, g.name, '')::text as name, s.created_at
from wiki_shares s left join members m on m.id = s.member_id left join groups g on g.id = s.group_id
where s.page_id = sqlc.arg(page_id) and s.owner_id::text = sqlc.arg(member)::text
order by 2 desc, lower(coalesce(m.display_name, g.name, '')), s.id;

-- name: MemberKindAndStatus :one
select member_type, status from members where id = $1;

-- name: GroupExists :one
select exists (select 1 from groups where id = $1);

-- name: ShareWithMember :exec
insert into wiki_shares (tenant_id, page_id, owner_id, member_id) values (app_tenant(), $1, $2, $3)
on conflict do nothing;

-- name: ShareWithGroup :exec
insert into wiki_shares (tenant_id, page_id, owner_id, group_id) values (app_tenant(), $1, $2, $3)
on conflict do nothing;

-- name: CountPageShares :one
select count(*) from wiki_shares where page_id = $1;

-- name: RemovePageShare :execrows
delete from wiki_shares where id = sqlc.arg(id) and page_id = sqlc.arg(page_id) and owner_id::text = sqlc.arg(member)::text;
