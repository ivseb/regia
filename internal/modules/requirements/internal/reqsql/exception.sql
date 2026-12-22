-- name: ExceptionByID :one
select x.element_id::text as id, e.ref::text as key, e.title, x.requirement_id::text as requirement_id, re.ref::text as requirement_key, re.title as requirement_title,
       coalesce(x.request_id::text, x.project_id::text, '')::text as request_id, x.impact_ids::text[] as impact_ids, x.reason, x.risk_level, x.risk_score, x.compensating, x.expires_on, x.stage,
       x.approval_request_id, x.requested_by, m.display_name as requested_by_name, x.approved_at, x.closed_at, x.notice_sent_at, x.created_at,
       coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as phase_cat, x.waiver_class_id, x.renewal_of, x.renewal_count
from ext_exception x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements re on (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = x.requirement_id
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by
where x.element_id = $1;

-- name: ExceptionByIDForUpdate :one
select x.element_id::text as id, e.ref::text as key, e.title, x.requirement_id::text as requirement_id, re.ref::text as requirement_key, re.title as requirement_title,
       coalesce(x.request_id::text, x.project_id::text, '')::text as request_id, x.impact_ids::text[] as impact_ids, x.reason, x.risk_level, x.risk_score, x.compensating, x.expires_on, x.stage,
       x.approval_request_id, x.requested_by, m.display_name as requested_by_name, x.approved_at, x.closed_at, x.notice_sent_at, x.created_at,
       coalesce(o.name, '')::text as phase, coalesce(o.category, '')::text as phase_cat, x.waiver_class_id, x.renewal_of, x.renewal_count
from ext_exception x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements re on (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id)) and re.tenant_id = x.tenant_id and re.id = x.requirement_id
join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by
where x.element_id = $1 for update of x;

-- name: PendingExceptionImpacts :many
select distinct unnest(impact_ids)::text from ext_exception
where requirement_id = sqlc.arg(requirement_id)::uuid and (stage in ('draft','pending') or (stage = 'approved' and expires_on >= sqlc.arg(today)::date));

-- name: ImpactKeys :many
select e.ref::text from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = any(sqlc.arg(ids)::uuid[]) order by e.number;

-- name: InsertException :exec
insert into ext_exception (tenant_id, element_id, requirement_id, request_id, project_id, impact_ids, reason, risk_level, risk_score,
	compensating, expires_on, requested_by, waiver_class_id, renewal_of, renewal_count)
values (app_tenant(), $1, $2, sqlc.narg(request_id), sqlc.narg(project_id), sqlc.arg(impact_ids)::uuid[], $3, $4, $5, $6, $7, sqlc.narg(requested_by), sqlc.narg(waiver_class_id), sqlc.narg(renewal_of), $8);

-- name: UpdateException :exec
update ext_exception set reason = $2, risk_level = $3, risk_score = $4, expires_on = $5, compensating = $6,
	notice_sent_at = null where element_id = $1;

-- name: ExceptionRenewals :one
select case when true then (select e.ref from ext_exception n join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id
	where n.renewal_of = sqlc.arg(element_id)::uuid order by n.created_at desc limit 1) end as renewed_by,
	case when true then (select e.ref from elements e where e.id::text = sqlc.arg(renewal_of)::text) end as renewal_of;

-- name: ResetExceptionToDraft :exec
update ext_exception set stage = 'draft', approval_request_id = null where element_id = $1;

-- name: ExceptionOverlaps :one
select exists (select 1 from ext_exception where requirement_id = sqlc.arg(requirement_id)::uuid and element_id <> sqlc.arg(element_id)::uuid and impact_ids && sqlc.arg(impact_ids)::uuid[]
	and element_id is distinct from sqlc.narg(renewal_of)::uuid and (stage = 'pending' or (stage = 'approved' and expires_on >= sqlc.arg(today)::date)));

-- name: SetExceptionPending :exec
update ext_exception set stage = 'pending', risk_score = $2, approval_request_id = sqlc.arg(approval_request_id)::uuid, closed_at = null
where element_id = $1;

-- name: SetExceptionApproved :exec
update ext_exception set stage = 'approved', approved_at = now(), closed_at = null, notice_sent_at = null where element_id = $1;

-- name: WaiveCells :exec
update applicability set progress = 'waived', exception_id = sqlc.arg(exception_id)::uuid, updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and target_element_id = any(sqlc.arg(impact_ids)::uuid[]) and progress <> 'verified';

-- name: MarkExceptionRenewed :exec
update ext_exception set stage = 'renewed', closed_at = coalesce(closed_at, now())
where element_id = $1 and stage in ('approved', 'expired');

-- name: SetExceptionRejected :exec
update ext_exception set stage = 'rejected', closed_at = now() where element_id = $1;

-- name: CloseException :exec
update ext_exception set stage = $2, closed_at = now() where element_id = $1;

-- name: ReopenWaivedCells :exec
update applicability set progress = 'open', updated_at = now()
where requirement_element_id = sqlc.arg(requirement_id)::uuid and exception_id = sqlc.arg(exception_id)::uuid and progress = 'waived';

-- name: ApprovalRequestElement :one
select element_id::text from approval_requests where id = $1;

-- name: RenewalPending :one
select exists (select 1 from ext_exception where renewal_of = sqlc.arg(element_id)::uuid and stage in ('draft', 'pending'));

-- name: RenewableCells :many
select target_element_id::text from applicability where requirement_element_id = sqlc.arg(requirement_id)::uuid
and target_element_id = any(sqlc.arg(impact_ids)::uuid[]) and progress <> 'verified';

-- name: TenantsWithApprovedExceptions :many
select distinct tenant_id::text from ext_exception where stage = 'approved';

-- name: MarkExceptionNoticeSent :exec
update ext_exception set notice_sent_at = now() where element_id = $1;
