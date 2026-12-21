-- name: EnsureNotification :one
insert into regulatory_notifications (tenant_id, id, incident_element_id, scheme_key, scheme_name, stage_key, stage_name,
	ordinal, due_rule, payload) values (app_tenant(), sqlc.arg(id), sqlc.arg(incident_id), sqlc.arg(scheme_key), sqlc.arg(scheme_name), sqlc.arg(stage_key), sqlc.arg(stage_name),
	sqlc.arg(ordinal), sqlc.arg(due_rule), sqlc.arg(payload))
on conflict (tenant_id, incident_element_id, scheme_key, stage_key) where scheme_key is not null do update
set status = case when regulatory_notifications.status = 'not_required' and regulatory_notifications.note like 'Riclassificato%' then 'pending'
                  else regulatory_notifications.status end,
    note = case when regulatory_notifications.status = 'not_required' and regulatory_notifications.note like 'Riclassificato%' then null
                else regulatory_notifications.note end
returning (xmax = 0)::bool as inserted;

-- name: InsertVoluntaryNotification :exec
insert into regulatory_notifications (tenant_id, id, incident_element_id, scheme_key, scheme_name, stage_key, stage_name,
	ordinal, payload) values (app_tenant(), sqlc.arg(id), sqlc.arg(incident_id), sqlc.arg(scheme_key), sqlc.arg(scheme_name), sqlc.arg(stage_key), 'Notifica volontaria', 1, sqlc.arg(payload));

-- name: SetNotificationDueAt :exec
update regulatory_notifications set due_at = sqlc.narg(due_at), updated_at = now() where id = sqlc.arg(id) and due_at is distinct from sqlc.narg(due_at);

-- name: ReleaseNotRequired :exec
update regulatory_notifications set status = 'not_required', note = 'Riclassificato: esito non più positivo', updated_at = now()
where incident_element_id = sqlc.arg(incident_id) and scheme_key = sqlc.arg(scheme_key) and status in ('pending', 'draft');

-- name: SaveNotificationDraft :exec
update regulatory_notifications set content = sqlc.arg(content), status = 'draft', note = null, updated_at = now() where id = sqlc.arg(id);

-- name: SubmitNotification :exec
update regulatory_notifications set status = 'submitted', content = sqlc.arg(content), submitted_at = sqlc.arg(submitted_at), submitted_by = sqlc.narg(submitted_by),
	reference = nullif(sqlc.arg(reference)::text, ''), channel = nullif(sqlc.arg(channel)::text, ''), note = nullif(sqlc.arg(note)::text, ''), updated_at = now() where id = sqlc.arg(id);

-- name: WaiveNotification :exec
update regulatory_notifications set status = 'not_required', note = sqlc.arg(note), updated_at = now() where id = sqlc.arg(id);

-- name: CorrectNotification :exec
update regulatory_notifications set submitted_at = sqlc.narg(submitted_at), reference = nullif(sqlc.arg(reference)::text, ''), channel = nullif(sqlc.arg(channel)::text, ''), updated_at = now() where id = sqlc.arg(id);

-- name: ReopenNotification :exec
update regulatory_notifications set status = sqlc.arg(status), note = null, updated_at = now() where id = sqlc.arg(id);

-- name: MarkNotificationReminded :exec
update regulatory_notifications set reminder_sent_at = coalesce(reminder_sent_at, now()),
	overdue_sent_at = case when sqlc.arg(overdue)::bool then now() else overdue_sent_at end where id = sqlc.arg(id);

-- name: InsertDraftVersion :one
insert into regulatory_notification_drafts (tenant_id, notification_id, version, content, fields, source, created_by)
values (app_tenant(), sqlc.arg(notification_id), coalesce((select max(version) from regulatory_notification_drafts where notification_id = sqlc.arg(notification_id)), 0) + 1,
	sqlc.arg(content), sqlc.arg(fields), sqlc.arg(source), sqlc.narg(created_by))
returning version;
