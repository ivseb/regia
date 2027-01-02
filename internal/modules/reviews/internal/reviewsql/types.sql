-- name: ReviewTypes :many
select rt.id, rt.key, rt.name, rt.description, coalesce(rt.unit_id::text, '')::text as unit_id, coalesce(t.code, t.id::text, '')::text as unit_key,
       coalesce(t.name, aa.name, '')::text as unit, rt.area_key, lm.display_name as unit_lead,
       (select count(*) from unit_members um where um.tenant_id = t.tenant_id and um.unit_id = t.id
         and (um.valid_to is null or um.valid_to >= current_date))::int as unit_members,
       rt.scope, rt.template_key, q.name as template, q.version as template_version,
       rt.mandatory, rt.outcomes, rt.deciders, rt.owner_roles, rt.sla_days, rt.reminder_days, rt.escalation_days,
       rt.compile_days, rt.watch_days, rt.watch_roles,
       rt.archived, t.manager_id as lead_id, q.id as template_id, rt.output_fields
from review_types rt
left join org_units t on t.tenant_id = rt.tenant_id and t.id = rt.unit_id
left join advice_areas aa on aa.tenant_id = rt.tenant_id and aa.key = rt.area_key
left join members lm on lm.tenant_id = t.tenant_id and lm.id = t.manager_id
left join questionnaire_templates q on q.tenant_id = rt.tenant_id and q.key = rt.template_key and q.status = 'published'
where (sqlc.narg(ref)::text is null or rt.id::text = sqlc.narg(ref)::text or rt.key = sqlc.narg(ref)::text)
order by rt.archived, rt.name;

-- name: InsertReviewType :exec
insert into review_types (tenant_id, id, key, name, description, unit_id, area_key, scope, template_key, mandatory, outcomes, deciders, owner_roles, output_fields,
  sla_days, reminder_days, escalation_days, compile_days, watch_days, watch_roles)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), sqlc.arg(description), sqlc.narg(unit_id), sqlc.narg(area_key), sqlc.arg(scope), sqlc.arg(template_key),
  sqlc.arg(mandatory), sqlc.arg(outcomes), sqlc.arg(deciders), sqlc.arg(owner_roles), sqlc.arg(output_fields),
  sqlc.arg(sla_days), sqlc.arg(reminder_days), sqlc.narg(escalation_days), sqlc.narg(compile_days), sqlc.narg(watch_days), sqlc.arg(watch_roles)::text[]);

-- name: UpdateReviewType :exec
update review_types set
  name = coalesce(nullif(trim(sqlc.narg(name)::text), ''), name), description = coalesce(sqlc.narg(description)::text, description),
  unit_id = case when sqlc.arg(set_unit)::bool then sqlc.narg(unit_id)::uuid else unit_id end, area_key = coalesce(sqlc.narg(area_key)::text, area_key),
  scope = coalesce(sqlc.narg(scope)::text, scope), template_key = coalesce(sqlc.narg(template_key)::text, template_key),
  mandatory = coalesce(sqlc.narg(mandatory)::bool, mandatory), outcomes = coalesce(sqlc.narg(outcomes)::jsonb, outcomes), deciders = coalesce(sqlc.narg(deciders)::text, deciders),
  owner_roles = coalesce(sqlc.narg(owner_roles)::text[], owner_roles), archived = coalesce(sqlc.narg(archived)::bool, archived), output_fields = coalesce(sqlc.narg(output_fields)::jsonb, output_fields),
  sla_days = coalesce(sqlc.narg(sla_days)::int, sla_days), reminder_days = coalesce(sqlc.narg(reminder_days)::int, reminder_days),
  escalation_days = case when sqlc.arg(set_escalation)::bool then sqlc.narg(escalation_days)::int else escalation_days end,
  compile_days = case when sqlc.arg(set_compile)::bool then sqlc.narg(compile_days)::int else compile_days end,
  watch_days = case when sqlc.arg(set_watch)::bool then sqlc.narg(watch_days)::int else watch_days end,
  watch_roles = coalesce(sqlc.narg(watch_roles)::text[], watch_roles), updated_at = now()
where id = sqlc.arg(id);

-- name: TypeOutputFields :one
select output_fields from review_types where id = $1;

-- name: AnswersTypesOfTemplate :many
-- I tipi in uso con questo modello le cui valutazioni si chiudono con l'esito calcolato dalle risposte.
select name, outcomes from review_types where template_key = $1 and deciders = 'answers' and not archived order by name;

-- name: TypeScope :one
select scope from review_types where key = $1;
