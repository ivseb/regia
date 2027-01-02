-- name: LockCell :exec
select 1 from applicability where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid for update;

-- name: MarkCellReady :exec
update applicability set progress = 'to_verify', implemented_by = sqlc.narg(implemented_by), implemented_at = now(), implementation_note = sqlc.arg(note)::text, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: MarkOpenCellReady :execrows
update applicability set progress = 'to_verify', implemented_by = sqlc.narg(implemented_by), implemented_at = now(), implementation_note = sqlc.arg(note)::text, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid and progress = 'open';

-- name: MarkCellVerified :exec
update applicability set progress = 'verified', verified_by = sqlc.narg(verified_by), verified_at = sqlc.arg(verified_at)::pg_catalog.timestamptz, last_verification_id = sqlc.arg(verification_id)::uuid, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: MarkCellVerifiedAutomatically :exec
update applicability set progress = 'verified', verified_by = null, verified_at = sqlc.arg(verified_at)::pg_catalog.timestamptz, last_verification_id = sqlc.arg(verification_id)::uuid, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: MarkCellRejected :exec
update applicability set progress = 'open', last_verification_id = sqlc.arg(verification_id)::uuid, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: ImplementCellFromTest :exec
update applicability set implemented_at = coalesce(implemented_at, sqlc.arg(at)::pg_catalog.timestamptz),
	implementation_note = case when implementation_note = '' then sqlc.arg(note)::text else implementation_note end
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = sqlc.arg(impact_id)::uuid;

-- name: LockReadyCells :many
-- Nell'ordine degli id, così due verifiche in blocco insieme si aspettano senza bloccarsi a vicenda.
select id::text from applicability where id = any(sqlc.arg(ids)::uuid[]) and progress = 'to_verify' order by id for update;

-- name: ProjectRequests :many
select request_id::text from project_requests where project_id = $1 order by created_at, request_id;

-- name: BulkPending :many
-- I requisiti del perimetro con qualcosa da accettare, da realizzare o da verificare. Le colonne «mine» contano le celle
-- che la persona ha realizzato, o che sono del suo team.
select x.element_id::text as id, x.stage, x.verification_method as method, coalesce(re.process_version_id::text, '')::text as process_version_id,
       (count(*) filter (where c.progress = 'open'))::int as open,
       (count(*) filter (where c.progress = 'open' and m.team))::int as open_mine,
       (count(*) filter (where c.progress = 'to_verify'))::int as to_verify,
       (count(*) filter (where c.progress = 'to_verify' and (m.team or c.implemented_by::text = sqlc.arg(member_id)::text)))::int as to_verify_mine
from ext_requirement x
join elements re on re.tenant_id = x.tenant_id and re.id = x.element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
left join lateral (
  select a.progress, a.implemented_by, a.target_element_id, coalesce(xi.team_id, xw.team_id) as team_id
  from applicability a
  join elements ie on ie.tenant_id = a.tenant_id and ie.id = a.target_element_id and ie.deleted_at is null and (ie.confidential_root_id is null or conf_viewer_ok(ie.confidential_root_id))
  left join options io on io.tenant_id = ie.tenant_id and io.id = ie.state_id
  left join ext_impact xi on xi.tenant_id = a.tenant_id and xi.element_id = a.target_element_id
  left join ext_work_package xw on xw.tenant_id = a.tenant_id and xw.element_id = a.target_element_id
  where a.tenant_id = x.tenant_id and a.requirement_element_id = x.element_id and a.status = 'applicable' and coalesce(io.category, '') <> 'cancelled'
    and (sqlc.arg(target_id)::text = '' or a.target_element_id::text = sqlc.arg(target_id)::text)
) c on true
left join lateral (
  select (exists (select 1 from org_units t where t.tenant_id = x.tenant_id and t.id = c.team_id and (t.manager_id::text = sqlc.arg(member_id)::text
            or exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id and tm.member_id::text = sqlc.arg(member_id)::text)))
          or exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'team_lead'
            where sh.element_id = c.target_element_id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, nullif(sqlc.arg(member_id)::text, '')::uuid))) as team
) m on c.target_element_id is not null
where (x.project_id = nullif(sqlc.arg(project_id)::text, '')::uuid or (x.project_id is null and x.request_id = any(sqlc.arg(request_ids)::uuid[])))
  and x.stage <> 'not_applicable'
  and (c.target_element_id is not null or (sqlc.arg(target_id)::text = '' and x.stage = 'proposed' and x.scope = 'project'))
group by x.element_id, x.stage, x.verification_method, re.process_version_id
having x.stage = 'proposed' or count(*) filter (where c.progress in ('open', 'to_verify')) > 0;
