-- name: C4Relations :many
-- Le relazioni delle categorie indicate che toccano uno degli elementi.
select r.id, rt.key, rt.outward_name, rt.inward_name, r.source_id, r.target_id, r.attrs
from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.ea_category = any(sqlc.arg(categories)::text[])
where r.source_id = any(sqlc.arg(ids)::uuid[]) or r.target_id = any(sqlc.arg(ids)::uuid[])
order by r.created_at, r.id;

-- name: TechnologiesOfApplications :many
select at.application_id, tc.id, tc.name, tc.version, tc.category
from application_technologies at join technologies tc on tc.tenant_id = at.tenant_id and tc.id = at.technology_id
where at.application_id = any(sqlc.arg(ids)::uuid[]) order by lower(tc.name);

-- name: ServicesOfApplication :many
select id, name, coalesce(provider, '')::text as provider, coalesce(repository, '')::text as repository from services
where archived_at is null and application_element_id = sqlc.arg(application_id)::uuid order by lower(name);

-- name: MemberDisplayName :one
select display_name from members where id = $1;

-- name: ExistingC4Diagram :one
select id from diagrams where kind = sqlc.arg(kind) and layout->'c4'->>'root_id' = sqlc.arg(root_id)::text order by created_at limit 1;

-- name: StakeholderActors :many
select r.name, coalesce(string_agg(distinct coalesce(m.display_name, g.name), ', '), '')::text as who
from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
where sh.element_id = sqlc.arg(element_id)::uuid group by r.id, r.name order by r.name limit 5;
