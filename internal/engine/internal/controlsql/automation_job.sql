-- name: AutomationSettings :one
select enabled, run_hour, max_per_run from automation_settings;

-- name: SaveAutomationSettings :exec
insert into automation_settings (tenant_id, enabled, run_hour, max_per_run)
values (app_tenant(), @enabled::bool, @run_hour::int, @max_per_run::int)
on conflict (tenant_id) do update set enabled = excluded.enabled, run_hour = excluded.run_hour,
    max_per_run = excluded.max_per_run, updated_at = now();

-- name: DateFieldsOfType :many
select f.id::text as id, f.key, f.name, t.key as type_key from type_fields tf
join field_defs f on f.tenant_id = tf.tenant_id and f.id = tf.field_id
join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id
where tf.type_id = @type_id::uuid and tf.space_id is null and f.data_type in ('date', 'datetime') and not f.archived
order by tf.ordinal, f.name;

-- name: ElementTypeKey :one
select key from element_types where id = @type_id::uuid;

-- name: TenantIDs :many
select id::text from tenants;

-- name: DeleteSkippedRuleRuns :exec
delete from rule_runs where status = 'skipped' and fired_at < @before;

-- name: DeleteOldAutomationLog :exec
delete from automation_log where at < @before;

-- name: TimedRuleVersions :many
select v.id::text as id, v.process_id::text as process_id, v.number, v.definition,
       coalesce(v.published_at, v.created_at) as published, p.type_id::text as type_id, t.key as type_key
from process_versions v
join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
where v.status <> 'draft'
  and v.definition @? '$.rules[*] ? (@.on starts with "at:" || @.on starts with "every:")'
  and exists (select 1 from elements e where e.process_version_id = v.id and e.deleted_at is null)
order by p.key, v.number;

-- name: OpenElementsDueEvery :many
select e.id::text from elements e
where e.process_version_id = @version_id::uuid
  and e.deleted_at is null and not e.is_draft and e.number is not null
  and not exists (select 1 from options o where o.tenant_id = e.tenant_id and o.id = e.state_id and o.category in ('done', 'cancelled'))
  and not exists (select 1 from rule_runs rr where rr.process_id = @process_id::uuid and rr.rule_key = @rule_key::text and rr.element_id = e.id and rr.occurrence = @occurrence::text)
order by e.number limit @max_rows::int;

-- name: RuleRunKeys :many
select (element_id::text || '|' || occurrence)::text from rule_runs
where process_id = @process_id::uuid and rule_key = @rule_key::text and fired_at > now() - make_interval(days => @days::int);

-- name: InsertRuleRun :one
insert into rule_runs (tenant_id, process_id, version_id, rule_key, element_id, occurrence, event)
values (app_tenant(), @process_id::uuid, @version_id::uuid, @rule_key::text, @element_id::uuid, @occurrence::text, @event::text)
on conflict (tenant_id, process_id, rule_key, element_id, occurrence) do nothing
returning id::text;

-- name: FinishRuleRun :exec
update rule_runs set status = @status::text, note = left(@note::text, 1000) where id = @id::uuid;

-- name: RuleRunsOfRule :many
select coalesce(e.ref, '')::text as element_key, e.title as element_title, rr.occurrence, coalesce(v.number, 0)::int as version, rr.status, rr.note, rr.fired_at
from rule_runs rr
join process_definitions p on p.tenant_id = rr.tenant_id and p.id = rr.process_id
join elements e on e.tenant_id = rr.tenant_id and e.id = rr.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join process_versions v on v.tenant_id = rr.tenant_id and v.id = rr.version_id
where (p.key = @process::text or p.id::text = @process::text) and rr.rule_key = @rule_key::text and rr.status <> 'skipped'
order by rr.fired_at desc limit @max_rows::int;

-- name: OpenElementIDsOfType :many
select e.id::text from elements e where e.type_id = @type_id::uuid
  and e.deleted_at is null and not e.is_draft and e.number is not null
  and not exists (select 1 from options o where o.tenant_id = e.tenant_id and o.id = e.state_id and o.category in ('done', 'cancelled'))
order by e.number desc limit @max_rows::int;
