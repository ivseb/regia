-- name: ReadGuide :one
select revision, plan, updated_at from setup_guide;

-- name: SaveGuide :execrows
insert into setup_guide(tenant_id,plan)
select app_tenant(),sqlc.arg(plan)::jsonb where sqlc.arg(revision)::int=0 or exists(select from setup_guide where revision=sqlc.arg(revision)::int)
on conflict(tenant_id) do update set plan=excluded.plan,revision=setup_guide.revision+1,updated_at=now()
where setup_guide.revision=sqlc.arg(revision)::int;

-- name: OpenAssignment :execrows
insert into setup_assignments(tenant_id,owner_id,changed_by)
select app_tenant(),id,sqlc.arg(member_id)::uuid from config_assignments where id=sqlc.arg(owner)::uuid
on conflict do nothing;

-- name: CancelAssignment :execrows
delete from setup_assignments where owner_id=sqlc.arg(owner)::uuid and revision=sqlc.arg(revision)::int;

-- name: SetAssignmentState :execrows
update setup_assignments set changed_by=sqlc.arg(member_id)::uuid,state=sqlc.arg(state)::text,revision=revision+1,changed_at=now()
where owner_id=sqlc.arg(owner)::uuid and revision=sqlc.arg(revision)::int and state<>sqlc.arg(state)::text;

-- name: ReviewAssignment :execrows
update setup_assignments i set changed_by=sqlc.arg(member_id)::uuid,state=sqlc.arg(state)::text,revision=i.revision+1,changed_at=now()
from config_assignments o where i.owner_id=o.id and i.owner_id=sqlc.arg(owner)::uuid and i.revision=sqlc.arg(revision)::int and i.state='open'
and (sqlc.arg(admin)::bool or assignment_held(o.member_id,o.group_id,o.holder_unit_id,sqlc.arg(member_id)::uuid));

-- name: ListAssignments :many
select o.id::text as owner,o.area::text as area,o.kind::text as kind,o.key::text as key,i.state,i.revision from setup_assignments i
join config_assignments o on o.id=i.owner_id where sqlc.arg(admin)::bool or assignment_held(o.member_id,o.group_id,o.holder_unit_id,sqlc.arg(member_id)::uuid) order by o.area,o.id;
