-- name: ConfidentialRoot :one
select confidential_root_id from elements where id = @element_id::uuid;

-- name: ConfCanSee :one
select conf_can_see(@root_id::uuid, @member_id::uuid) as ok;

-- name: GroupSeesConfidentialRoot :one
select (exists (select 1 from element_visibility where element_id = @root_id::uuid and group_id::text = @group_id::text)
    or exists (select 1 from role_assignments where element_id = @root_id::uuid and group_id::text = @group_id::text))::boolean as ok;

-- name: RoleLosers :many
select coalesce(sh.member_id, sh.group_id)::text as holder from role_assignments sh
    join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    where sh.element_id = @element_id::uuid and r.key = @role::text and (sh.member_id is not null or sh.group_id is not null)
      and not (sh.member_id is not null and sh.member_id::text = @member_id::text)
      and not (sh.group_id is not null and sh.group_id::text = @group_id::text);

-- name: IsTeamLeadOf :one
select exists (
    select 1 from org_units t where t.kind = 'team' and t.manager_id = @member_id::uuid and t.id in (
        select team_id from ext_work_package where element_id = @element_id::uuid
        union all select team_id from ext_impact where element_id = @element_id::uuid)) as ok;

-- name: IsBodyPerson :one
select exists (
    select 1 from governance_bodies b where b.kind = @kind::text and not b.archived
      and (b.chair_id = @member_id::uuid or exists (select 1 from governance_body_members m
           where m.tenant_id = b.tenant_id and m.body_id = b.id and m.member_id = @member_id::uuid))) as ok;

-- name: ListProjectRoles :many
select r.key::text as key, pr.required from project_roles pr
    join roles r on r.tenant_id = pr.tenant_id and r.id = pr.role_id order by pr.ordinal, r.key;

-- name: ListApprovalPolicyRoles :many
select distinct (r #>> '{}')::text as role from approval_policies p, jsonb_path_query(p.rules, 'lax $.**.role') r
    where p.type_id = @type_id::uuid and p.active and jsonb_typeof(r) = 'string' order by 1;

-- name: ListObjectRoles :many
select key::text as key, name from roles where 'object' = any(scopes) order by name;

-- name: IsCustomType :one
select (not is_system)::boolean as custom from element_types where id = @type_id::uuid;

-- name: IsConfidential :one
select (confidential_root_id is not null)::boolean as confidential from elements where id = @element_id::uuid;

-- name: GroupExistsByID :one
select exists (select 1 from groups where id::text = @id::text) as ok;

-- name: ReadableByUnit :many
select e.id::text from elements e where e.id = any(@ids::uuid[])
    and (e.unit_id = any(@units::uuid[]) or e.shared_read && @reach::uuid[]
      or (e.unit_id in (select id from org_units where visibility = 'open') and member_internal(@member_id::uuid)));

-- name: SpaceAccessRow :one
select coalesce(settings->>'access' = 'restricted', false)::boolean as restricted, space_access(id, sqlc.narg(member_id)::uuid) as perms,
    case when true then (select t.id from org_units t where t.kind = 'team' and t.space_id = spaces.id and not t.archived order by t.created_at limit 1) end as team
from spaces where id = @space_id::uuid;

-- name: ListScopedSpaces :many
select s.id::text as id, coalesce(s.settings->>'access' = 'restricted', false)::boolean as restricted, space_access(s.id, sqlc.narg(member_id)::uuid) as perms
from spaces s
where s.settings->>'access' = 'restricted'
   or exists (select 1 from role_assignments ra where ra.tenant_id = s.tenant_id and ra.space_id = s.id);

-- name: ElementsSpaceAccess :many
-- I permessi sullo spazio si calcolano una volta per spazio, non una volta per elemento.
with wanted as (
    select e.id, e.space_id from elements e where e.id = any(@ids::uuid[])
), access as materialized (
    select sp.id, coalesce(sp.settings->>'access' = 'restricted', false)::boolean as restricted, space_access(sp.id, sqlc.narg(member_id)::uuid) as perms
    from spaces sp where sp.id in (select space_id from wanted)
)
select w.id::text as id, a.restricted, a.perms from wanted w join access a on a.id = w.space_id;

-- name: ProgramAllowsEdit :one
select program_allows_edit(@element_id::uuid, @member_id::uuid) as ok;

-- name: ElementAssignedCan :one
select (element_assigned_can(@element_id::uuid, @member_id::uuid, 'element.write')
  or exists (select from elements e where e.id = @element_id::uuid and e.assignee_id = @member_id::uuid
    and member_internal(@member_id::uuid) and not member_only_reviews(@member_id::uuid)))::boolean as ok;

-- name: LastStateChange :one
select case when true then (select max(created_at) from activities where element_id = @element_id::uuid and kind = 'state') end as last_change;
