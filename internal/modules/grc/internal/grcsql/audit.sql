-- name: FrameworkKeyExists :one
select exists (select 1 from frameworks where key = sqlc.arg(key));

-- name: InsertEngagement :one
insert into grc_audit_engagements (tenant_id, title, framework_key, period_from, period_to, note, created_by)
values (app_tenant(), sqlc.arg(title), sqlc.narg(framework_key), sqlc.arg(period_from), sqlc.arg(period_to), sqlc.arg(note), sqlc.narg(created_by))
returning id::text;

-- name: InsertAuditScope :exec
insert into grc_audit_scope (tenant_id, engagement_id, element_id, kind)
values (app_tenant(), sqlc.arg(engagement_id), sqlc.arg(element_id), sqlc.arg(kind)) on conflict do nothing;

-- name: CountExplicitControlScope :one
select count(*) from grc_audit_scope where engagement_id = sqlc.arg(engagement_id) and kind = 'control';

-- name: ExplicitScopeControlIDs :many
select element_id::text from grc_audit_scope where engagement_id = sqlc.arg(engagement_id) and kind = 'control';

-- name: FrameworkScopeControlIDs :many
select distinct cr.control_element_id::text from control_requirements cr join requirements r on r.id = cr.requirement_id
join framework_versions v on v.id = r.version_id join frameworks f on f.id = v.framework_id where f.key = sqlc.arg(framework_key);

-- name: AllControlIDs :many
select element_id::text from ext_control;

-- name: ScopeApplications :many
select e.id::text as id, e.ref, e.title from grc_audit_scope g
join elements e on e.tenant_id = g.tenant_id and e.id = g.element_id join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where g.engagement_id = sqlc.arg(engagement_id) and g.kind = 'application' order by e.title;

-- name: ListEngagements :many
select g.id::text as id, g.title, coalesce(g.framework_key, '')::text as framework, g.period_from, g.period_to, g.status, g.note,
  coalesce(m.display_name, '')::text as created_by, g.created_at, g.closed_at
from grc_audit_engagements g left join members m on m.tenant_id = g.tenant_id and m.id = g.created_by
where sqlc.narg(id)::uuid is null or g.id = sqlc.narg(id)::uuid
order by (g.status = 'open') desc, g.created_at desc;

-- name: EngagementCounts :one
select
  (select count(*) from grc_audit_reviews where engagement_id = sqlc.arg(engagement_id) and control_element_id = any(sqlc.arg(control_ids)::uuid[]))::bigint as reviewed,
  (select count(*) from grc_audit_requests where engagement_id = sqlc.arg(engagement_id) and status = 'open')::bigint as open_requests,
  (select count(*) from grc_audit_requests where engagement_id = sqlc.arg(engagement_id) and status = 'open' and due_date < current_date)::bigint as overdue_requests,
  (select count(*) from grc_audit_findings where engagement_id = sqlc.arg(engagement_id) and status <> 'closed')::bigint as open_findings,
  (select count(*) from grc_audit_samples where engagement_id = sqlc.arg(engagement_id))::bigint as samples;

-- name: EngagementControls :many
select e.id::text as id, e.ref, e.title, coalesce(m.display_name, '')::text as owner, x.effectiveness,
  coalesce(r.conclusion, '')::text as conclusion,
  (select count(*) from grc_audit_samples sa where sa.engagement_id = sqlc.arg(engagement_id) and sa.control_element_id = e.id)::bigint as samples,
  (select count(*) from grc_audit_sample_items si join grc_audit_samples sa on sa.tenant_id = si.tenant_id and sa.id = si.sample_id
    where sa.engagement_id = sqlc.arg(engagement_id) and sa.control_element_id = e.id and si.outcome = 'pending')::bigint as sample_pending,
  (select count(*) from grc_audit_requests q where q.engagement_id = sqlc.arg(engagement_id) and q.control_element_id = e.id and q.status = 'open')::bigint as open_requests,
  (select count(*) from grc_audit_findings f where f.engagement_id = sqlc.arg(engagement_id) and f.control_element_id = e.id and f.status <> 'closed')::bigint as open_findings
from ext_control x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join members m on m.tenant_id = x.tenant_id and m.id = x.owner_id
left join grc_audit_reviews r on r.tenant_id = x.tenant_id and r.engagement_id = sqlc.arg(engagement_id) and r.control_element_id = x.element_id
where e.id = any(sqlc.arg(control_ids)::uuid[]) order by e.number;

-- name: CloseEngagement :exec
update grc_audit_engagements set status = 'closed', closed_at = now() where id = sqlc.arg(id);

-- name: UpsertAuditReview :exec
insert into grc_audit_reviews (tenant_id, engagement_id, control_element_id, conclusion, note, reviewed_by)
values (app_tenant(), sqlc.arg(engagement_id), sqlc.arg(control_id), sqlc.arg(conclusion), sqlc.arg(note), sqlc.narg(reviewed_by))
on conflict (tenant_id, engagement_id, control_element_id) do update set conclusion = excluded.conclusion, note = excluded.note,
  reviewed_by = excluded.reviewed_by, reviewed_at = now();
