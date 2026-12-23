-- name: MemberDisplayName :one
select display_name from members where id::text = @id::text;

-- name: StakeholderRoleName :one
select name from roles where 'object' = any(scopes) and key = @key::text;

-- name: ProcessName :one
select name from process_definitions where key = @key_or_id::text or id::text = @key_or_id::text;

-- name: ProcessDraft :one
select v.id::text as id, v.number, md5(v.definition::text || v.changes::text)::text as hash, v.definition
from process_versions v
join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
where (p.key = @key_or_id::text or p.id::text = @key_or_id::text) and v.status = 'draft';

-- name: PublishedProcessNumber :one
select coalesce(max(v.number), 0)::int4 from process_versions v
join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
where (p.key = @key_or_id::text or p.id::text = @key_or_id::text) and v.status = 'published';

-- name: ProcessVersionDefinition :one
select definition from process_versions where id = @version_id::uuid;

-- name: ConfidentialHiddenFrom :many
with roots as (
    select e.confidential_root_id as id from elements e
    where e.confidential_root_id is not null
      and (e.id = any(@ids::uuid[]) or e.id = any (array(select element_ref_id(x) from unnest(@refs::text[]) x))))
select m::text from unnest(@members::uuid[]) m
where exists (select 1 from roots r where not conf_can_see(r.id, m));

-- name: CustomFieldNames :many
select key, name from field_defs where not is_system order by lower(name);

-- name: ConfigOwnerLabels :many
select coalesce(g.name, m.display_name, u.name)::text as label
from config_assignments o
left join groups g on g.tenant_id = o.tenant_id and g.id = o.group_id
left join members m on m.tenant_id = o.tenant_id and m.id = o.member_id
left join org_units u on u.tenant_id = o.tenant_id and u.id = o.holder_unit_id
where o.area = @area::text and ((o.kind = '' and o.key = '') or (o.kind = @kind::text and o.key = @key::text))
order by o.kind = '', lower(coalesce(g.name, m.display_name, u.name));

-- name: ProcessEntityIDs :many
select id::text from process_definitions where key = @key::text or id::text = @key::text;

-- name: ReviewTemplateEntityIDs :many
select id::text from questionnaire_templates where key = @key::text;

-- name: ReviewTypeEntityIDs :many
select id::text from review_types where key = @key::text;

-- name: RequirementCatalogEntityIDs :many
select id::text from requirement_catalogs where key = @key::text;
