-- name: TeamList :many
select t.id as id, t.name, t.manager_id as lead_id, l.display_name as lead, sp.key as space_key
from org_units t left join members l on l.tenant_id = t.tenant_id and l.id = t.manager_id
left join spaces sp on sp.tenant_id = t.tenant_id and sp.id = t.space_id
where t.kind = 'team' and not t.archived order by t.name;

-- name: TeamPeople :many
select tm.unit_id as team_id, m.id as member_id, m.display_name as name, m.email, m.job_profile as role, tm.allocation_pct as allocation,
	m.weekly_hours::float8 as person_hours,
	exists (select 1 from member_absences a where a.member_id = m.id and current_date between a.from_date and a.to_date and a.hours_per_day is null) as absent_now
from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
join members m on m.tenant_id = tm.tenant_id and m.id = tm.member_id
where m.status <> 'anonymized' order by m.display_name;

-- name: ManagesTeam :one
select exists (select 1 from org_units where kind = 'team' and id::text = sqlc.arg(team_id)::text and manager_id = sqlc.arg(member_id)::uuid);

-- name: AssignableMember :one
select exists (select 1 from members where id::text = $1 and status in ('active', 'invited') and member_type <> 'service');

-- name: TeamActive :one
select exists (select 1 from org_units where kind = 'team' and id::text = $1 and not archived);

-- name: UpsertTeamMember :exec
insert into unit_members (tenant_id, unit_id, member_id, allocation_pct)
values (app_tenant(), sqlc.arg(team_id)::uuid, sqlc.arg(member_id)::uuid, sqlc.arg(allocation)::smallint)
on conflict (tenant_id, unit_id, member_id) do update set
  allocation_pct = case when sqlc.arg(set_allocation)::bool then excluded.allocation_pct else unit_members.allocation_pct end;

-- name: SetJobProfile :exec
update members set job_profile = sqlc.arg(role)::text where id::text = sqlc.arg(member_id)::text and (job_profile is null or sqlc.arg(overwrite)::bool);

-- name: SetTeamLead :exec
update org_units set manager_id = sqlc.arg(member_id)::uuid where id::text = sqlc.arg(team_id)::text;

-- name: ClearTeamLead :exec
update org_units set manager_id = null where id::text = sqlc.arg(team_id)::text and manager_id = sqlc.arg(member_id)::uuid;

-- name: DeleteTeamMember :execrows
delete from unit_members where unit_id::text = sqlc.arg(team_id)::text and member_id::text = sqlc.arg(member_id)::text;

-- name: ClearTeamLeadText :exec
update org_units set manager_id = null where id::text = sqlc.arg(team_id)::text and manager_id::text = sqlc.arg(member_id)::text;

-- name: IsTeamLeadOfMember :one
select exists (select 1 from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
	where tm.member_id::text = sqlc.arg(member_id)::text and t.manager_id = sqlc.arg(lead_id)::uuid);
