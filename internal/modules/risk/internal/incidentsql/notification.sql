-- name: NotificationsOfIncident :many
select n.id::text as id, n.incident_element_id::text as incident_id, e.ref::text as incident_key, e.title as incident, coalesce(n.scheme_key, '') as scheme_key, coalesce(n.scheme_name, '') as scheme_name,
       coalesce(n.stage_key, '') as stage_key, coalesce(n.stage_name, '') as stage_name, n.ordinal, n.status, n.due_at, n.content, coalesce(n.payload->>'hint', '')::text as hint,
       n.reference, n.channel, n.note, n.submitted_at, m.display_name as submitted_by, n.due_rule
from regulatory_notifications n
join elements e on e.tenant_id = n.tenant_id and e.id = n.incident_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join members m on m.tenant_id = n.tenant_id and m.id = n.submitted_by
where n.incident_element_id = sqlc.arg(incident_id) order by n.scheme_key, n.ordinal;

-- name: GetNotification :one
select n.id::text as id, n.incident_element_id::text as incident_id, e.ref::text as incident_key, e.title as incident, coalesce(n.scheme_key, '') as scheme_key, coalesce(n.scheme_name, '') as scheme_name,
       coalesce(n.stage_key, '') as stage_key, coalesce(n.stage_name, '') as stage_name, n.ordinal, n.status, n.due_at, n.content, coalesce(n.payload->>'hint', '')::text as hint,
       n.reference, n.channel, n.note, n.submitted_at, m.display_name as submitted_by, n.due_rule
from regulatory_notifications n
join elements e on e.tenant_id = n.tenant_id and e.id = n.incident_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join members m on m.tenant_id = n.tenant_id and m.id = n.submitted_by
where n.id::text = sqlc.arg(id);

-- name: LockNotification :one
select n.id::text as id, n.incident_element_id::text as incident_id, e.ref::text as incident_key, e.title as incident, coalesce(n.scheme_key, '') as scheme_key, coalesce(n.scheme_name, '') as scheme_name,
       coalesce(n.stage_key, '') as stage_key, coalesce(n.stage_name, '') as stage_name, n.ordinal, n.status, n.due_at, n.content, coalesce(n.payload->>'hint', '')::text as hint,
       n.reference, n.channel, n.note, n.submitted_at, m.display_name as submitted_by, n.due_rule
from regulatory_notifications n
join elements e on e.tenant_id = n.tenant_id and e.id = n.incident_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join members m on m.tenant_id = n.tenant_id and m.id = n.submitted_by
where n.id::text = sqlc.arg(id) for update of n;

-- name: OpenNotifications :many
select n.id::text as id, n.incident_element_id::text as incident_id, e.ref::text as incident_key, e.title as incident, coalesce(n.scheme_key, '') as scheme_key, coalesce(n.scheme_name, '') as scheme_name,
       coalesce(n.stage_key, '') as stage_key, coalesce(n.stage_name, '') as stage_name, n.ordinal, n.status, n.due_at, n.content, coalesce(n.payload->>'hint', '')::text as hint,
       n.reference, n.channel, n.note, n.submitted_at, m.display_name as submitted_by, n.due_rule
from regulatory_notifications n
join elements e on e.tenant_id = n.tenant_id and e.id = n.incident_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join members m on m.tenant_id = n.tenant_id and m.id = n.submitted_by
where n.status in ('pending', 'draft') order by n.due_at nulls last, n.ordinal limit 200;

-- name: DueNotifications :many
select n.id::text as id, n.incident_element_id::text as incident_id, e.ref::text as incident_key, e.title as incident, coalesce(n.scheme_key, '') as scheme_key, coalesce(n.scheme_name, '') as scheme_name,
       coalesce(n.stage_key, '') as stage_key, coalesce(n.stage_name, '') as stage_name, n.ordinal, n.status, n.due_at, n.content, coalesce(n.payload->>'hint', '')::text as hint,
       n.reference, n.channel, n.note, n.submitted_at, m.display_name as submitted_by, n.due_rule
from regulatory_notifications n
join elements e on e.tenant_id = n.tenant_id and e.id = n.incident_element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join members m on m.tenant_id = n.tenant_id and m.id = n.submitted_by
where n.status in ('pending', 'draft') and n.due_at is not null
	and ((n.reminder_sent_at is null and n.due_at <= sqlc.arg(warn_before)) or (n.overdue_sent_at is null and n.due_at < sqlc.arg(now))) for update of n skip locked;

-- name: HasDraftVersions :one
select exists (select 1 from regulatory_notification_drafts where notification_id = sqlc.arg(notification_id));

-- name: DraftVersions :many
select d.version, d.content, d.fields, d.source, coalesce(m.display_name, '')::text as created_by, d.created_at
from regulatory_notification_drafts d left join members m on m.tenant_id = d.tenant_id and m.id = d.created_by
where d.notification_id = sqlc.arg(notification_id) and (sqlc.arg(version_only)::int = 0 or d.version = sqlc.arg(version_only)::int) order by d.version desc limit 100;
