-- name: TenantsWithPhaseLimits :many
select distinct v.tenant_id::text as tenant_id from process_versions v, jsonb_array_elements(v.definition->'phases') p
where v.status in ('published', 'superseded') and (p->>'max_days')::int > 0;

-- name: ElementsInLimitedPhases :many
-- Gli elementi che stanno in una fase con un limite di permanenza e per cui, in questa permanenza, l'avviso non è ancora
-- partito. La permanenza comincia dall'ultimo cambio di fase, o dalla nascita se non è mai cambiata.
with limited as (
  select v.id as version_id, p->>'name' as phase, (p->>'max_days')::int as max_days,
    array(select jsonb_array_elements_text(coalesce(p->'late_roles', '[]'::jsonb)))::text[] as late_roles
  from process_versions v, jsonb_array_elements(v.definition->'phases') p
  where v.status in ('published', 'superseded') and (p->>'max_days')::int > 0
)
select e.id, coalesce(l.phase, '')::text as phase, coalesce(l.max_days, 0)::int as max_days, l.late_roles, coalesce(s.since, e.created_at)::timestamptz as since
from elements e
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category not in ('done', 'cancelled')
join limited l on l.version_id = e.process_version_id and lower(l.phase) = lower(o.name)
cross join lateral (select coalesce(max(a.created_at), e.created_at) as since from activities a
  where a.tenant_id = e.tenant_id and a.element_id = e.id and a.kind = 'state') s
left join phase_limit_notices n on n.tenant_id = e.tenant_id and n.element_id = e.id
where e.deleted_at is null and not e.is_draft and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and cardinality(l.late_roles) > 0 and (n.element_id is null or n.phase_since <> s.since);

-- name: MarkPhaseLimitNotified :exec
insert into phase_limit_notices (tenant_id, element_id, phase_since) values (app_tenant(), @element_id, @phase_since)
on conflict (tenant_id, element_id) do update set phase_since = excluded.phase_since, notified_at = now();
