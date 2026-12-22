-- name: AudienceGroups :many
select g.id::text as id, g.name, (select count(*) from group_effective_members(g.id))::int as members
from groups g order by g.name limit 500;

-- name: AudienceRoles :many
select r.id::text as id, r.name from roles r order by r.name limit 200;
