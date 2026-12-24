-- name: ElementTypeExists :one
select exists (select 1 from element_types where key = $1);

-- name: AddMemberRole :execrows
insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id)
select app_tenant(), sqlc.arg(element_id)::uuid, r.id, sqlc.narg(member_id)::uuid, sqlc.narg(group_id)::uuid from roles r where r.key = sqlc.arg(role_key)::text on conflict do nothing;

-- name: AddUnitRole :execrows
insert into role_assignments (tenant_id, element_id, role_id, holder_unit_id)
select app_tenant(), sqlc.arg(element_id)::uuid, r.id, sqlc.arg(unit_id)::uuid from roles r where r.key = sqlc.arg(role_key)::text on conflict do nothing;

-- name: VerifierUnit :one
-- L'unità della competenza con quella chiave (area piena finché non ne ha una), altrimenti l'unità con quel codice o id.
select v.unit_id::text as unit_id, v.area::text as area from (
  select coalesce(a.unit_id::text, '') as unit_id, case when a.unit_id is null then a.key else '' end as area, 1 as ord
  from advice_areas a where a.key = sqlc.arg(ref)::text
  union all
  select u.id::text, '', 2 from org_units u where (u.code = sqlc.arg(ref)::text or u.id::text = sqlc.arg(ref)::text) and u.kind <> 'supplier'
    and (not sqlc.arg(active)::bool or not u.archived)) v
order by v.ord limit 1;

-- name: RoleHolders :many
select coalesce(sh.member_id::text, '')::text as member, coalesce(sh.group_id::text, '')::text as grp, coalesce(sh.holder_unit_id::text, '')::text as unit,
	coalesce((select array_agg(um.member_id::text) from unit_members um where um.tenant_id = sh.tenant_id and um.unit_id = sh.holder_unit_id
	  and (um.valid_to is null or um.valid_to >= current_date)), '{}')::text[] as people
from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
where sh.element_id = sqlc.arg(element_id)::uuid and r.key = sqlc.arg(role_key)::text;

-- name: UnitManager :one
select manager_id from org_units where id = $1;

-- name: UnitPeople :many
select member_id::text from unit_members where unit_id = $1
and (valid_to is null or valid_to >= current_date);

-- name: VerifierNames :many
select coalesce(m.display_name, g.name, '')::text from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)::text
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = sqlc.arg(element_id)::uuid order by 1;

-- name: AlignVerifier :exec
update ext_requirement x set verifier_unit_id = t.id, verifier_role = null
from org_units t
where x.element_id = sqlc.arg(element_id)::uuid and t.tenant_id = x.tenant_id
  and (select count(*) from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)::text
       where sh.element_id = sqlc.arg(element_id)::uuid) = 1
  and t.id = (select sh.holder_unit_id from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)::text
       where sh.element_id = sqlc.arg(element_id)::uuid and sh.holder_unit_id is not null limit 1)
  and x.verifier_unit_id is distinct from t.id;

-- name: DeleteRoleAssignments :exec
delete from role_assignments where element_id = sqlc.arg(element_id)::uuid and role_id = (select id from roles where key = sqlc.arg(role_key)::text);

-- name: IsImplementer :one
select (exists (select 1 from scope_impacts x join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
		where x.element_id = sqlc.arg(impact_id)::uuid and (t.manager_id = sqlc.arg(member_id)::uuid or exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id and tm.member_id = sqlc.arg(member_id)::uuid)))
	or exists (select 1 from ext_work_package x join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
		where x.element_id = sqlc.arg(impact_id)::uuid and (t.manager_id = sqlc.arg(member_id)::uuid or exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id and tm.member_id = sqlc.arg(member_id)::uuid)))
	or exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id = sqlc.arg(impact_id)::uuid and r.key = 'team_lead'
		  and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid)))::bool;

-- name: VerifierRoleID :one
select id::text from roles where key = sqlc.arg(key)::text;

-- name: IsVerifierAnywhere :one
select (exists (select 1 from role_assignments sh where sh.role_id = sqlc.arg(role_id)::uuid and sh.element_id is not null and sh.member_id = sqlc.arg(member_id)::uuid)
	or exists (select 1 from role_assignments sh where sh.role_id = sqlc.arg(role_id)::uuid and sh.element_id is not null
	           and sh.group_id in (select gm.group_id from group_members gm where gm.member_id = sqlc.arg(member_id)::uuid))
	or exists (select 1 from role_assignments sh where sh.role_id = sqlc.arg(role_id)::uuid and sh.element_id is not null
	           and sh.holder_unit_id in (select member_unit_ids(sqlc.arg(member_id)::uuid))))::bool;
