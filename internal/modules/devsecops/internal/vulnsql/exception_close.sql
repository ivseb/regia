-- name: EndException :one
update vuln_exceptions set status = sqlc.arg(status), closed_at = sqlc.arg(closed_at) where id = sqlc.arg(id) returning approval_request_id;

-- name: CancelExceptionApproval :execrows
update approval_requests set status = 'cancelled', closed_at = sqlc.arg(closed_at) where id = sqlc.arg(id) and status = 'pending';

-- name: SkipPendingApprovalSteps :exec
update approval_steps set decision = 'skipped' where request_id = sqlc.arg(request_id) and decision = 'pending';

-- name: RefreshApprovalAssignees :exec
select approval_refresh_assignees(sqlc.arg(request_id));

-- name: ReleaseExceptionFindings :many
with old as (select f.id, f.stage, f.service_id::text as svc from findings f where f.exception_id = sqlc.arg(exception_id)::uuid for update),
upd as (update findings f set exception_id = null,
          stage = case when f.stage = 'exception' then 'open' else f.stage end,
          status = case when f.status = 'accepted' then 'open' else f.status end,
          notice_level = 0
        from old where f.id = old.id returning f.id, old.stage as from_stage, f.stage as to_stage, old.svc),
ev as (insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
       select app_tenant(), id, sqlc.arg(at), sqlc.narg(actor_id)::uuid, sqlc.arg(kind), from_stage, to_stage, sqlc.arg(note)::text from upd)
select distinct svc::text from upd where svc is not null;

-- name: ExceptionByApproval :one
select id::text, application_id::text, number, until, requested_by, renewal_of from vuln_exceptions
where approval_request_id = sqlc.arg(approval_request_id)::uuid for update;

-- name: ApproveException :exec
update vuln_exceptions set status = 'approved', decided_at = sqlc.arg(decided_at) where id = sqlc.arg(id);

-- name: MoveFindingsToRenewal :exec
update findings f set exception_id = sqlc.arg(id)::uuid from vuln_exception_findings l
where l.exception_id = sqlc.arg(id) and l.finding_id = f.id and f.stage in ('open','taken','in_progress','exception')
  and (f.exception_id is null or f.exception_id = sqlc.arg(renewal_of)::uuid);

-- name: MarkExceptionRenewed :exec
update vuln_exceptions set status = 'renewed', closed_at = coalesce(closed_at, sqlc.arg(closed_at))
where id = sqlc.arg(id) and status in ('approved', 'expired');

-- name: AcceptExceptionFindings :exec
with old as (select id, stage from findings where exception_id = sqlc.arg(exception_id)::uuid and stage in ('open','taken','in_progress') for update),
upd as (update findings f set stage = 'exception', status = case when f.status = 'open' then 'accepted' else f.status end
        from old where f.id = old.id returning f.id, old.stage as from_stage)
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
select app_tenant(), id, sqlc.arg(at), sqlc.narg(actor_id)::uuid, 'exception_approved', from_stage, 'exception', sqlc.arg(note)::text from upd;

-- name: RejectException :exec
update vuln_exceptions set status = 'rejected', decided_at = sqlc.arg(decided_at), closed_at = sqlc.arg(decided_at) where id = sqlc.arg(id);

-- name: RejectExceptionFindings :exec
with upd as (update findings set exception_id = null where exception_id = sqlc.arg(exception_id)::uuid returning id, stage)
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
select app_tenant(), id, sqlc.arg(at), sqlc.narg(actor_id)::uuid, 'exception_rejected', stage, stage, sqlc.arg(note)::text from upd;

-- name: LapsedExceptionIDs :many
select id::text from vuln_exceptions where status in ('pending','approved') and until < sqlc.arg(today)::date for update skip locked;

-- name: LapsedExceptionDetail :one
select application_id::text, number, requested_by, until from vuln_exceptions where id = sqlc.arg(id);

-- name: ExpiringExceptions :many
select id::text, application_id::text, number, requested_by, until from vuln_exceptions
where status = 'approved' and notice_sent_at is null and until >= sqlc.arg(today)::date and until <= sqlc.arg(today)::date + sqlc.arg(days)::int * interval '1 day' for update skip locked;

-- name: MarkExceptionNoticeSent :exec
update vuln_exceptions set notice_sent_at = sqlc.arg(notice_sent_at) where id = sqlc.arg(id);

-- name: ApplicationTeamManagers :many
select t.manager_id::text from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where a.element_id = sqlc.arg(application_id) and t.manager_id is not null;

-- name: ApplicationContacts :many
-- Chi avvisare per l'applicazione: il referente del team; senza referente, i suoi componenti di oggi.
select coalesce(t.manager_id, um.member_id)::text as id from ext_application a
join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join unit_members um on um.tenant_id = t.tenant_id and um.unit_id = t.id and t.manager_id is null
  and (um.valid_to is null or um.valid_to >= current_date)
where a.element_id = sqlc.arg(application_id)::uuid and coalesce(t.manager_id, um.member_id) is not null group by 1;
