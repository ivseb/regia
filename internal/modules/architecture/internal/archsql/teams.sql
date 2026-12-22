-- name: LeadsTeam :one
select exists (select 1 from org_units where kind = 'team' and manager_id = sqlc.arg(member_id)::uuid);

-- name: TeamByID :one
select id, name, manager_id from org_units where kind = 'team' and id::text = sqlc.arg(id)::text;

-- name: ArchivedTeams :many
select id, name from org_units where kind = 'team' and archived order by lower(name);

-- name: LockTeam :one
select name, archived from org_units where kind = 'team' and id = $1 for update;

-- name: ApplicationsOwnedByTeam :one
select count(*) from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
where a.owner_team_id = sqlc.arg(team_id)::uuid and e.deleted_at is null;

-- name: SetTeamArchived :exec
update org_units set archived = $2 where kind = 'team' and id = $1;

-- name: TeamLeadName :one
select m.display_name from org_units t left join members m on m.tenant_id = t.tenant_id and m.id = t.manager_id where t.id = $1;

-- name: ActiveTeamExists :one
select exists (select 1 from org_units where kind = 'team' and lower(name) = lower(sqlc.arg(name)::text) and not archived);

-- name: ActiveTeamByName :one
select id, name from org_units where kind = 'team' and lower(name) = lower(sqlc.arg(name)::text) and not archived;
