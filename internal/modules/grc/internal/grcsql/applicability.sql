-- name: LegalEntityByTarget :one
select id, coalesce(code, '')::text as code, name from org_units where kind = 'company' and not archived
and (id::text = sqlc.arg(target)::text or lower(code) = lower(sqlc.arg(target)::text));

-- name: ApplicationElementByCode :one
select element_id from ext_application where lower(code) = lower(sqlc.arg(code)::text);

-- name: LegalEntityScopes :many
select id, coalesce(code, '')::text as code, name from org_units where kind = 'company' and not archived order by name;

-- name: ScopeElementIDs :many
select e.id from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where t.key = any(sqlc.arg(types)::text[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
order by e.number;

-- name: ListRules :many
select r.id, r.key, r.name, r.description, coalesce(r.framework_key, '')::text as framework_key, r.refs, r.control_ids::text[] as control_ids,
  r.scope_kind, r.condition, r.active,
  coalesce((select array_agg(coalesce(e.ref, e.id::text) order by e.number)
    from elements e join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where e.id = any(r.control_ids)), '{}')::text[] as control_keys
from grc_applicability_rules r order by r.ordinal, r.key;

-- name: FrameworkLeafRequirements :many
select r.id, r.ref from frameworks f
join framework_versions v on v.framework_id = f.id and v.status = 'published'
join requirements r on r.version_id = v.id
where f.key = sqlc.arg(key) and r.kind not in ('chapter','annex') and not exists (select 1 from requirements c where c.parent_id = r.id)
order by f.owner_tenant_id is null, r.ordinal;

-- name: RuleMatchCounts :many
select rule_key, count(distinct coalesce(target_element_id, target_org_unit_id)) as matches from applicability
where rule_key is not null and requirement_element_id is null group by rule_key;

-- name: DeleteAllRules :exec
delete from grc_applicability_rules;

-- name: UpsertRule :exec
insert into grc_applicability_rules (tenant_id, id, key, name, description, framework_key, refs, control_ids,
  scope_kind, condition, active, ordinal, updated_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(key), sqlc.arg(name), sqlc.arg(description), sqlc.narg(framework_key), sqlc.arg(refs),
  sqlc.arg(control_ids)::uuid[], sqlc.arg(scope_kind), sqlc.arg(condition), sqlc.arg(active), sqlc.arg(ordinal), sqlc.narg(updated_by))
on conflict (tenant_id, key) do update set name = excluded.name, description = excluded.description,
  framework_key = excluded.framework_key, refs = excluded.refs, control_ids = excluded.control_ids, scope_kind = excluded.scope_kind,
  condition = excluded.condition, active = excluded.active, updated_by = excluded.updated_by, updated_at = now();

-- name: DeleteRuleApplicability :exec
delete from applicability where rule_key is not null and requirement_element_id is null;

-- name: InsertRuleApplicability :execrows
insert into applicability (tenant_id, id, requirement_id, control_element_id, scope_kind, target_element_id,
  target_org_unit_id, status, rule_key, justification)
select app_tenant(), gen_random_uuid(), nullif(x.req, '')::uuid, nullif(x.ctrl, '')::uuid, x.kind,
  case when x.kind = 'legal_entity' then null else x.target::uuid end,
  case when x.kind = 'legal_entity' then x.target::uuid end, 'applicable', x.rule, 'Regola ' || x.rule
from unnest(sqlc.arg(reqs)::text[], sqlc.arg(ctrls)::text[], sqlc.arg(kinds)::text[], sqlc.arg(targets)::text[], sqlc.arg(rules)::text[]) as x(req, ctrl, kind, target, rule)
on conflict do nothing;

-- name: SetRecomputedAt :exec
insert into grc_settings (tenant_id, recomputed_at) values (app_tenant(), sqlc.arg(recomputed_at))
on conflict (tenant_id) do update set recomputed_at = excluded.recomputed_at;

-- name: RequirementExists :one
select exists (select 1 from requirements where id::text = sqlc.arg(id));

-- name: ClearRequirementDecisions :exec
delete from applicability where requirement_id = sqlc.arg(subject) and requirement_element_id is null and rule_key is null;

-- name: ClearControlDecisions :exec
delete from applicability where control_element_id = sqlc.arg(subject) and requirement_element_id is null and rule_key is null;

-- name: ReplaceRequirementRuleRow :exec
delete from applicability where requirement_id = sqlc.arg(subject) and requirement_element_id is null and scope_kind = sqlc.arg(scope_kind)
and target_element_id is not distinct from sqlc.narg(target_element_id)::uuid and target_org_unit_id is not distinct from sqlc.narg(target_org_unit_id)::uuid;

-- name: ReplaceControlRuleRow :exec
delete from applicability where control_element_id = sqlc.arg(subject) and requirement_element_id is null and scope_kind = sqlc.arg(scope_kind)
and target_element_id is not distinct from sqlc.narg(target_element_id)::uuid and target_org_unit_id is not distinct from sqlc.narg(target_org_unit_id)::uuid;

-- name: InsertRequirementDecision :exec
insert into applicability (tenant_id, id, requirement_id, scope_kind, target_element_id, target_org_unit_id,
  status, justification, decided_by) values (app_tenant(), sqlc.arg(id), sqlc.arg(subject), sqlc.arg(scope_kind), sqlc.narg(target_element_id),
  sqlc.narg(target_org_unit_id), sqlc.arg(status), sqlc.narg(justification), sqlc.narg(decided_by));

-- name: InsertControlDecision :exec
insert into applicability (tenant_id, id, control_element_id, scope_kind, target_element_id, target_org_unit_id,
  status, justification, decided_by) values (app_tenant(), sqlc.arg(id), sqlc.arg(subject), sqlc.arg(scope_kind), sqlc.narg(target_element_id),
  sqlc.narg(target_org_unit_id), sqlc.arg(status), sqlc.narg(justification), sqlc.narg(decided_by));
