-- name: ConfHiddenAmong :many
-- Le voci dell'elenco che la persona non vede perché riservate. La funzione si chiama solo per le riservate, che sono poche.
select e.id::text from elements e
where e.id = any(@ids::uuid[]) and e.confidential_root_id is not null
  and not coalesce(conf_can_see(e.confidential_root_id, @member_id::uuid) or conf_shared_ok(e.shared_read, @member_id::uuid), true);

-- name: ConfHiddenRoots :many
select conf_hidden_roots(@member_id::uuid)::text;

-- name: ConfRootOf :one
select e.confidential_root_id as root_id, coalesce(r.ref, '')::text as root_key
from elements e left join elements r on r.id = e.confidential_root_id
left join spaces sp on sp.id = r.space_id where e.id = @element_id::uuid;

-- name: ConfHolders :many
select ev.member_id, ev.group_id, coalesce(m.display_name, g.name, '')::text as name
from element_visibility ev left join members m on m.id = ev.member_id left join groups g on g.id = ev.group_id
where ev.element_id = @root_id::uuid order by 3;

-- name: ConfMarkedByActor :one
select coalesce((select a.actor_id = @member_id::uuid from activities a
    where a.element_id = @element_id::uuid and a.kind = 'confidential' and a.added->>'change' = 'on' order by a.id desc limit 1), false)::bool;

-- name: ConfRootID :one
select confidential_root_id from elements where id = @element_id::uuid;

-- name: ConfClearVisibility :exec
delete from element_visibility where element_id = @element_id::uuid;

-- name: ConfUnmarkTree :exec
with recursive d(id) as (
    select c.id from elements c where c.parent_id = @element_id::uuid and c.confidential_root_id is distinct from c.id
    union select c.id from elements c join d on c.parent_id = d.id where c.confidential_root_id is distinct from c.id)
update elements e set confidential_root_id = null
from (select @element_id::uuid as id union all select id from d) x where e.id = x.id;

-- name: ConfMarkTree :exec
with recursive d(id) as (
    select c.id from elements c where c.parent_id = @element_id::uuid and c.confidential_root_id is distinct from c.id
    union select c.id from elements c join d on c.parent_id = d.id where c.confidential_root_id is distinct from c.id)
update elements e set confidential_root_id = @element_id::uuid
from (select @element_id::uuid as id union all select id from d) x where e.id = x.id;

-- name: ConfAddMember :exec
insert into element_visibility (tenant_id, element_id, member_id) values (app_tenant(), @element_id::uuid, @member_id::uuid);

-- name: ConfAddGroup :exec
insert into element_visibility (tenant_id, element_id, group_id) values (app_tenant(), @element_id::uuid, @group_id::uuid);

-- name: ConfAddMemberIfMissing :exec
insert into element_visibility (tenant_id, element_id, member_id) values (app_tenant(), @element_id::uuid, @member_id::uuid)
on conflict do nothing;

-- name: ConfCanSee :one
select conf_can_see(@element_id::uuid, @member_id::uuid)::bool;

-- name: ConfList :many
select coalesce(member_id::text, '')::text as member_id, coalesce(group_id::text, '')::text as group_id
from element_visibility where element_id = @element_id::uuid;

-- name: ConfMemberActive :one
select exists (select 1 from members where id::text = @id::text and status = 'active');

-- name: ConfGroupExists :one
select exists (select 1 from groups where id::text = @id::text);

-- name: ConfAdminPending :one
select r.id::text as root_id, coalesce(r.ref, '')::text as root_key
from elements e join elements r on r.id = e.confidential_root_id
where e.id = @element_id::uuid
  -- il pubblico di conf_can_see senza org_privileged, che fa passare chi amministra
  and r.reporter_id is distinct from @member_id::uuid and r.created_by is distinct from @member_id::uuid
  and not element_assigned(r.id, @member_id::uuid)
  and not exists (select 1 from element_visibility ev where ev.element_id = r.id
    and (ev.member_id = @member_id::uuid or ev.group_id in (select member_groups(@member_id::uuid))))
  and not conf_shared_ok(e.shared_read, @member_id::uuid)
  and not exists (select 1 from activities a where a.element_id = r.id and a.kind = 'by_admin'
    and a.field_key = @action::text and a.actor_id = @member_id::uuid);

-- name: ConfAudienceNames :one
select coalesce(array_agg(n order by n), '{}')::text[] from (
    select m.display_name n from element_visibility v join members m on m.id = v.member_id where v.element_id = sqlc.narg(root_id)::uuid
    union select g.name from element_visibility v join groups g on g.id = v.group_id where v.element_id = sqlc.narg(root_id)::uuid) x;
