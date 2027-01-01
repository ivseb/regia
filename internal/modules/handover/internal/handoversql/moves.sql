-- name: ReassignControls :execrows
update ext_control set owner_id = sqlc.arg(to_id)::uuid where owner_id = sqlc.arg(from_id)::uuid;

-- name: ReassignTeams :execrows
update org_units set manager_id = sqlc.arg(to_id)::uuid where kind = 'team' and manager_id = sqlc.arg(from_id)::uuid and not archived;

-- name: ReassignSpaces :execrows
update spaces set lead_id = sqlc.arg(to_id)::uuid where lead_id = sqlc.arg(from_id)::uuid and not archived;

-- name: ReassignUnits :execrows
update org_units set manager_id = sqlc.arg(to_id)::uuid where kind <> 'team' and manager_id = sqlc.arg(from_id)::uuid and not archived;

-- name: ActiveMemberName :one
select display_name from members where id = sqlc.arg(id)::uuid and status = 'active' and member_type not in ('requester', 'service');

-- name: MoveBodyChairs :exec
update governance_bodies set chair_id = sqlc.arg(to_id)::uuid where chair_id = sqlc.arg(from_id)::uuid and not archived;

-- name: MoveBodySecretaries :exec
update governance_bodies set secretary_id = sqlc.arg(to_id)::uuid where secretary_id = sqlc.arg(from_id)::uuid and not archived;

-- name: MoveBodySeats :exec
insert into governance_body_members (tenant_id, body_id, member_id, voting)
select m.tenant_id, m.body_id, sqlc.arg(to_id)::uuid, m.voting from governance_body_members m
join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived
where m.member_id = sqlc.arg(from_id)::uuid
on conflict (tenant_id, body_id, member_id) do update set voting = governance_body_members.voting or excluded.voting;

-- name: SeatNewChairs :exec
insert into governance_body_members (tenant_id, body_id, member_id, voting)
select b.tenant_id, b.id, sqlc.arg(member_id)::uuid, true from governance_bodies b where b.chair_id = sqlc.arg(member_id)::uuid and not b.archived
on conflict (tenant_id, body_id, member_id) do update set voting = true;

-- name: DropBodySeats :exec
delete from governance_body_members m using governance_bodies b
where b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived and m.member_id = sqlc.arg(member_id)::uuid;

-- name: CopyConfigOwners :exec
insert into role_assignments (tenant_id, role_id, member_id, config_kind, config_key, expires_at, origin, reason, granted_by)
select c.tenant_id, c.role_id, sqlc.arg(to_id)::uuid, c.config_kind, c.config_key, c.expires_at, 'manual', sqlc.arg(reason)::text, nullif(sqlc.arg(by)::text, '')::uuid
from role_assignments c join roles r on r.tenant_id = c.tenant_id and r.id = c.role_id and r.config_area is not null
where c.member_id = sqlc.arg(from_id)::uuid and c.revoked_at is null and assignment_active(c.valid_from, c.expires_at)
  and not exists (select from role_assignments x where x.member_id = sqlc.arg(to_id)::uuid and x.role_id = c.role_id
    and x.config_kind is not distinct from c.config_kind and x.config_key is not distinct from c.config_key
    and x.revoked_at is null and assignment_active(x.valid_from, x.expires_at));

-- name: RevokeConfigOwners :execrows
update role_assignments c set expires_at = greatest(now(), c.valid_from), revoked_at = now(),
	revoked_by = nullif(sqlc.arg(by)::text, '')::uuid, revoke_reason = sqlc.arg(reason)::text
from roles r where r.tenant_id = c.tenant_id and r.id = c.role_id and r.config_area is not null
  and c.member_id = sqlc.arg(from_id)::uuid and c.revoked_at is null and assignment_active(c.valid_from, c.expires_at);

-- name: CopyUnitAssignments :exec
insert into role_assignments (tenant_id, role_id, member_id, unit_id, include_sub, expires_at, origin, reason, granted_by)
select ra.tenant_id, ra.role_id, sqlc.arg(to_id)::uuid, ra.unit_id, ra.include_sub, ra.expires_at, 'manual', sqlc.arg(reason)::text, nullif(sqlc.arg(by)::text, '')::uuid
from role_assignments ra
where ra.member_id = sqlc.arg(from_id)::uuid and ra.unit_id is not null and ra.revoked_at is null and ra.origin <> 'idp'
  and assignment_active(ra.valid_from, ra.expires_at)
  and not exists (select from role_assignments x where x.member_id = sqlc.arg(to_id)::uuid and x.unit_id = ra.unit_id and x.role_id = ra.role_id
    and x.revoked_at is null and assignment_active(x.valid_from, x.expires_at));

-- name: RevokeUnitAssignments :execrows
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
	revoked_by = nullif(sqlc.arg(by)::text, '')::uuid, revoke_reason = sqlc.arg(reason)::text
where member_id = sqlc.arg(from_id)::uuid and unit_id is not null and revoked_at is null and origin <> 'idp' and assignment_active(valid_from, expires_at);

-- name: ReassignTestItems :execrows
update test_set_items i set assignee_id = sqlc.arg(to_id)::uuid, updated_at = now() from test_sets s
where s.tenant_id = i.tenant_id and s.id = i.test_set_id and i.assignee_id = sqlc.arg(from_id)::uuid and s.origin = 'native' and s.status = 'open'
  and i.status in ('no_run', 'not_completed', 'blocked');

-- name: ReassignAuditRequests :execrows
update grc_audit_requests set assignee_id = sqlc.arg(to_id)::uuid where assignee_id = sqlc.arg(from_id)::uuid and status = 'open';
