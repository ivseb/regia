-- name: ConfigAssignmentsHeld :many
select area, kind, key from config_assignments
where assignment_held(member_id, group_id, holder_unit_id, @member_id::uuid);

-- name: LeadReviewTeams :many
select u.id::text as id, coalesce(u.code, u.id::text)::text as code from org_units u
where u.manager_id = @member_id::uuid and not u.archived
  and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id);

-- name: ReviewTypeKeysOfUnits :many
select key from review_types where unit_id::text = any(@unit_ids::text[]);

-- name: ReviewTemplateKeysOfUnits :many
select template_key from review_types group by template_key
having bool_and(unit_id::text = any(@unit_ids::text[]));

-- name: ListConfigOwners :many
select o.id::text as id, o.area, o.kind, o.key, o.group_id, g.name as group_name, o.member_id, m.display_name as member_name,
       o.holder_unit_id, u.name as unit_name,
       (case when o.group_id is not null then (select count(*) from group_effective_members(o.group_id))::int
             when o.holder_unit_id is not null then (select count(*) from unit_members um where um.unit_id = o.holder_unit_id
               and (um.valid_to is null or um.valid_to >= current_date))::int
             else 1 end)::int as people,
       o.note, o.created_at, cb.display_name as created_by
from config_assignments o
left join groups g on g.tenant_id = o.tenant_id and g.id = o.group_id
left join members m on m.tenant_id = o.tenant_id and m.id = o.member_id
left join org_units u on u.tenant_id = o.tenant_id and u.id = o.holder_unit_id
left join members cb on cb.tenant_id = o.tenant_id and cb.id = o.created_by
where (@area::text = '' or o.area = @area::text) and (@kind::text = '' or o.kind = @kind::text) and (@key::text = '' or o.key = @key::text)
order by o.area, o.kind, o.key, lower(coalesce(g.name, m.display_name, u.name));

-- name: ConfigOwnerByID :one
select o.id::text as id, o.area, o.kind, o.key, o.group_id, g.name as group_name, o.member_id, m.display_name as member_name,
       o.holder_unit_id, u.name as unit_name,
       (case when o.group_id is not null then (select count(*) from group_effective_members(o.group_id))::int
             when o.holder_unit_id is not null then (select count(*) from unit_members um where um.unit_id = o.holder_unit_id
               and (um.valid_to is null or um.valid_to >= current_date))::int
             else 1 end)::int as people,
       o.note, o.created_at, cb.display_name as created_by
from config_assignments o
left join groups g on g.tenant_id = o.tenant_id and g.id = o.group_id
left join members m on m.tenant_id = o.tenant_id and m.id = o.member_id
left join org_units u on u.tenant_id = o.tenant_id and u.id = o.holder_unit_id
left join members cb on cb.tenant_id = o.tenant_id and cb.id = o.created_by
where o.id = @id::uuid;

-- name: ImplicitReviewLeads :many
select 'review_type'::text as kind, y.key::text as key, y.name::text as name, t.manager_id::text as manager_id, m.display_name::text as manager_name
from review_types y join org_units t on t.tenant_id = y.tenant_id and t.id = y.unit_id
join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id
where t.manager_id is not null and not y.archived
union all
select 'review_template', y.template_key, coalesce((select q.name from questionnaire_templates q where q.key = y.template_key order by q.version desc limit 1), y.template_key),
       t.manager_id::text, m.display_name
from review_types y join org_units t on t.tenant_id = y.tenant_id and t.id = y.unit_id
join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id
where t.manager_id is not null and not y.archived
  and not exists (select 1 from review_types y2 join org_units t2 on t2.tenant_id = y2.tenant_id and t2.id = y2.unit_id
                  where y2.template_key = y.template_key and t2.manager_id is distinct from t.manager_id)
order by 1, 2;

-- name: ConfigGroupExists :one
select exists (select 1 from groups where id = @id::uuid);

-- name: ConfigUnitCanHold :one
select exists (select 1 from org_units where id = @id::uuid and not archived and kind <> 'supplier');

-- name: ConfigMemberCanHold :one
select exists (select 1 from members where id = @id::uuid and status = 'active'
    and member_type not in ('requester', 'service', 'supplier'));

-- name: ConfigRoleOf :one
select id::text from roles where config_area = @area::text and (scopes @> array['config']) = (@kind::text <> '');

-- name: ConfigAssignmentExists :one
select exists (select 1 from config_assignments c where c.area = @area::text and c.kind = @kind::text and c.key = @key::text
    and c.member_id is not distinct from nullif(@member_id::text, '')::uuid and c.group_id is not distinct from nullif(@group_id::text, '')::uuid
    and c.holder_unit_id is not distinct from nullif(@holder_unit_id::text, '')::uuid);

-- name: InsertConfigAssignment :exec
insert into role_assignments (tenant_id, id, role_id, member_id, group_id, holder_unit_id,
    config_kind, config_key, origin, reason, granted_by)
values (app_tenant(), @id::uuid, @role_id::uuid, nullif(@member_id::text, '')::uuid, nullif(@group_id::text, '')::uuid, nullif(@holder_unit_id::text, '')::uuid,
    nullif(@kind::text, ''), nullif(@key::text, ''), 'manual', nullif(@reason::text, ''), nullif(@granted_by::text, '')::uuid);

-- name: ConfigAssignmentForRemoval :one
select c.area, c.kind, c.key, c.group_id, c.member_id, c.holder_unit_id, ra.role_id::text as role_id
from config_assignments c join role_assignments ra on ra.tenant_id = c.tenant_id and ra.id = c.id
where c.id = @id::uuid for update of ra;

-- name: RevokeConfigAssignment :exec
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
    revoked_by = nullif(@revoked_by::text, '')::uuid where id = @id::uuid;
