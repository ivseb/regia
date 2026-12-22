-- name: ListTeams :many
select u.id, coalesce(u.code, u.id::text)::text as key, u.name,
       (select count(*) from unit_members um where um.tenant_id = u.tenant_id and um.unit_id = u.id
         and (um.valid_to is null or um.valid_to >= current_date))::int as members,
       u.manager_id as lead_id, m.display_name as lead, u.archived
from org_units u
left join members m on m.tenant_id = u.tenant_id and m.id = u.manager_id
where u.kind <> 'supplier' and (
  exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id)
  or exists (select 1 from ext_requirement q where q.tenant_id = u.tenant_id and q.verifier_unit_id = u.id))
order by u.archived, u.name;

-- name: TeamByRef :one
select u.id, coalesce(u.code, u.id::text)::text as key, u.name,
       (select count(*) from unit_members um where um.tenant_id = u.tenant_id and um.unit_id = u.id
         and (um.valid_to is null or um.valid_to >= current_date))::int as members,
       u.manager_id as lead_id, m.display_name as lead, u.archived
from org_units u
left join members m on m.tenant_id = u.tenant_id and m.id = u.manager_id
where u.kind <> 'supplier'
  and (u.id::text = sqlc.arg(ref)::text or u.code = sqlc.arg(ref)::text or lower(u.name) = lower(sqlc.arg(ref)::text))
order by u.id::text = sqlc.arg(ref)::text desc, coalesce(u.code = sqlc.arg(ref)::text, false) desc, u.kind = 'team' desc, u.archived
limit 1;

-- name: UnitMembers :many
select um.member_id::text from unit_members um
join members m on m.tenant_id = um.tenant_id and m.id = um.member_id and m.status = 'active'
where um.unit_id = sqlc.arg(unit_id)::uuid and (um.valid_to is null or um.valid_to >= current_date);

-- name: UnitMemberNames :many
select m.display_name from unit_members um
join members m on m.tenant_id = um.tenant_id and m.id = um.member_id and m.status = 'active'
where um.unit_id = sqlc.arg(unit_id)::uuid and (um.valid_to is null or um.valid_to >= current_date) order by m.display_name;

-- name: UnitHasMember :one
select unit_has_member(sqlc.arg(unit_id)::uuid, sqlc.arg(member_id)::uuid)::bool as member;

-- name: MemberDisplayName :one
select display_name from members where id = $1;

-- name: ActiveMemberName :one
select display_name from members where id::text = $1 and status = 'active';

-- name: MemberNames :many
select id::text as id, display_name from members where id::text = any($1::text[]);

-- name: ReviewTypeName :one
select name from review_types where key = $1;

-- name: ReviewTypeKeyExists :one
select exists (select 1 from review_types where key = $1);

-- name: TemplateKeyExists :one
select exists (select 1 from questionnaire_templates where key = $1);

-- name: ObjectRoleExists :one
select exists (select 1 from roles where key = sqlc.arg(key)::text and 'object' = any(scopes));
