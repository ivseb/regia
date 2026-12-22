-- name: ReleaseInclusion :one
select included_keys, payload_sha256 from releases where id = $1;

-- name: ReleaseListedItems :many
select e.id::text, e.ref, e.title, t.key, t.name, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as state_category,
	case when true then e.ref = any(sqlc.arg(keys)::text[]) end as listed, (coalesce(m.display_name, '') || ' · ' || coalesce(a.reason, ''))::text as reason
from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join release_attestations a on a.tenant_id = e.tenant_id and a.release_id = sqlc.arg(release_id) and a.payload_hash = sqlc.arg(payload_hash)::text and a.element_id = e.id
left join members m on m.tenant_id = e.tenant_id and m.id = a.author
where e.tenant_id = app_tenant() and e.deleted_at is null and e.number is not null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
and (e.ref = any(sqlc.arg(keys)::text[]) or e.id in (select element_id from release_attestations where release_id = sqlc.arg(release_id) and payload_hash = sqlc.arg(payload_hash)::text)) order by e.ref;

-- name: PlanRemovedItems :many
select e.id::text, e.ref, i.removed_reason, i.baseline, i.removed_at from release_manual_items i join elements e on e.id = i.element_id and e.tenant_id = i.tenant_id
where i.plan_id = sqlc.arg(plan_id)::uuid and i.removed_at is not null and e.deleted_at is null and e.ref is not null order by i.removed_at desc limit 200;

-- name: ScopeTestResults :many
select r.target_id::text, r.source_id::text, i.status
from test_sets s join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
join relations r on r.tenant_id = i.tenant_id and r.source_id = i.test_case_id
join relation_types rt on rt.id = r.type_id and rt.tenant_id = r.tenant_id
where rt.key = 'verifies' and r.target_id = any(sqlc.arg(target_ids)::uuid[]) and s.application_element_id = sqlc.arg(application_id)::uuid and s.release = sqlc.arg(version)::text
and test_origin_counts(s.origin, s.application_element_id) and not test_set_superseded(s.origin, s.source_key);

-- name: ConfirmItemAttestation :execrows
insert into release_attestations (tenant_id, release_id, element_id, payload_hash, author, reason)
select tenant_id, id, sqlc.arg(element_id)::uuid, payload_sha256, sqlc.arg(author)::uuid, sqlc.arg(reason)::text from releases where id = sqlc.arg(release_id) and withdrawn_reason is null on conflict do nothing;

-- name: LockScopePlans :many
select id::text, (scope_frozen_at is not null)::boolean as frozen, coalesce(application_id::text, '')::text as app, coalesce(space_id::text, '')::text as space, version
from release_plans where id = any(sqlc.arg(ids)::uuid[]) and status = 'planned' order by id for update;

-- name: FreezePlanScope :exec
update release_plans set scope_frozen_at = now() where id = $1;

-- name: FreezeManualItems :exec
update release_manual_items set baseline = true where plan_id = sqlc.arg(plan_id)::uuid and removed_at is null;

-- name: NamePlan :exec
update release_plans set display_name = $2 where id = $1;

-- name: RemoveManualItem :one
update release_manual_items set removed_at = now(), removed_by = sqlc.arg(removed_by)::uuid, removed_reason = sqlc.arg(reason)::text
where plan_id = sqlc.arg(plan_id)::uuid and element_id = sqlc.arg(element_id)::uuid and removed_at is null returning id::text;

-- name: AddManualItem :execrows
insert into release_manual_items (tenant_id, id, plan_id, element_id, reason, added_by)
select app_tenant(), sqlc.arg(id)::uuid, sqlc.arg(plan_id)::uuid, sqlc.arg(element_id)::uuid, sqlc.arg(reason)::text, sqlc.arg(added_by)::uuid
where not exists (select 1 from release_manual_items where plan_id = sqlc.arg(plan_id)::uuid and element_id = sqlc.arg(element_id)::uuid and removed_at is null);

-- name: PlanDuties :many
select x.duty, m.id::text, m.display_name, m.status = 'active' as active, coalesce(b.id::text, '')::text as backup, coalesce(b.display_name, '')::text as substitute, coalesce(b.status = 'active', false)::boolean as available
from release_duties x join members m on m.tenant_id = x.tenant_id and m.id = x.member_id
left join members b on b.tenant_id = x.tenant_id and b.id = x.substitute_id where x.plan_id = $1 order by x.duty;

-- name: DeleteDuty :exec
delete from release_duties where plan_id = $1 and duty = $2;

-- name: CountDutyMembers :one
select count(*) from members where id = any(sqlc.arg(ids)::uuid[]) and status = 'active' and member_type = 'standard';

-- name: DutyConflict :one
select exists (select 1 from release_duties where plan_id = sqlc.arg(plan_id) and duty <> sqlc.arg(duty)::text
 and (duty = 'executor' or sqlc.arg(duty)::text = 'executor') and (member_id = any(sqlc.arg(ids)::uuid[]) or substitute_id = any(sqlc.arg(ids)::uuid[])));

-- name: SaveDuty :exec
insert into release_duties (tenant_id, plan_id, duty, member_id, substitute_id) values (app_tenant(), sqlc.arg(plan_id), sqlc.arg(duty)::text, sqlc.arg(member_id)::uuid, nullif(sqlc.arg(backup)::text, '')::uuid)
on conflict (tenant_id, plan_id, duty) do update set member_id = excluded.member_id, substitute_id = excluded.substitute_id;
