-- name: ReleaseList :many
-- sort: application, status, date o manual; vuoto, i pianificati prima e poi i più recenti. Chi non ha il dato resta in fondo.
-- La sottoquery «run» ripete envRunningSQL (vulnview.go) con la condizione sul servizio del rilascio.
with x as (
  select 'release'::text as kind, r.id as id, r.version, sv.name as service, coalesce(ap.title, '') as application, coalesce(xa.code, '') as app_code,
    coalesce(ap.ref, '') as app_key, ''::text as space, coalesce(en.name, '') as environment, coalesce(en.is_production, pub.production, false) as production,
    case when r.environment_id is null then case when pub.production then 'production' else 'published' end
         when en.is_production and cur.is_current then 'production' else 'released' end as status, case when true then r.released_at end as at, case when p.planned_for is null then null else to_char(p.planned_for, 'YYYY-MM-DD') end as planned_for,
    c.number as change_number, re.ref as request_key, re.title as request_title, p.id as plan_id,
    (select count(*)::int from release_manual_items mi where mi.removed_at is null and (mi.release_id = r.id or mi.plan_id = p.id)) as manual_items,
    r.released_at as sort_at, case when r.environment_id is null then coalesce(cardinality(pub.envs), 0) > 0 else cur.is_current end as is_cur,
    coalesce(pub.envs, '{}') as running_in, r.manual_at, mby.display_name as manual_by, r.manual_reason
  from releases r
  left join members mby on mby.tenant_id = r.tenant_id and mby.id = r.manual_by
  cross join lateral (select not exists (
    select 1 from releases r2 where r2.tenant_id = r.tenant_id and r2.service_id = r.service_id and r2.environment_id is not distinct from r.environment_id
      and r2.withdrawn_reason is null and (r2.released_at, r2.id) > (r.released_at, r.id)) and not exists (
    select 1 from installations i where i.tenant_id = r.tenant_id and i.service_id = r.service_id and i.environment_id = r.environment_id
      and i.retired_at >= r.released_at) as is_current) cur
  -- Una versione pubblicata non ha un ambiente suo: gira dove un deploy l'ha messa e nessuno l'ha sostituita.
  left join lateral (select array_agg(run.name order by run.ordinal, run.name) as envs, bool_or(run.is_production) as production
    from (select distinct on (d.service_id, d.environment_id) d.service_id, d.environment_id, e.name, e.ordinal, e.is_production,
        d.version, d.started_at, d.release_id
      from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
      where d.service_id is not null and d.status in ('succeeded', 'running') and not e.ignored and not e.temporary and d.service_id = r.service_id
      order by d.service_id, d.environment_id, d.started_at desc) run
    where r.environment_id is null and lower(run.version) = lower(r.version)) pub on true
  join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
  left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
  left join elements ap on ap.tenant_id = sv.tenant_id and ap.id = sv.application_element_id and ap.deleted_at is null
  left join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
  left join ext_application xa on xa.tenant_id = ap.tenant_id and xa.element_id = ap.id
  left join changes c on c.tenant_id = r.tenant_id and c.id = coalesce(r.change_id, (select rc.change_id from release_changes rc
    join changes c2 on c2.tenant_id = rc.tenant_id and c2.id = rc.change_id where rc.release_id = r.id and c2.kind <> 'version' order by c2.created_at desc limit 1)) and c.kind <> 'version'
  left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
  left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
  left join release_plans p on p.tenant_id = r.tenant_id and p.release_id = r.id
  where r.withdrawn_reason is null
    -- Un'applicazione riservata che chi legge non vede non ha né rilasci né piani.
    and not exists (select 1 from elements hap where hap.tenant_id = sv.tenant_id and hap.id = sv.application_element_id
      and hap.confidential_root_id is not null and not conf_viewer_ok(hap.confidential_root_id))
  union all
  select 'plan', p.id, p.version, coalesce(sv.name, ''), coalesce(ap.title, ''), coalesce(xa.code, ''),
    coalesce(ap.ref, ''), coalesce(sp.name, ''), coalesce(p.environment, ''), coalesce(en.is_production, p.environment = any(sqlc.arg(production_envs)::text[])),
    p.status, null::timestamptz, case when p.planned_for is null then null else to_char(p.planned_for, 'YYYY-MM-DD') end,
    c.number, re.ref, re.title, p.id,
    (select count(*)::int from release_manual_items mi where mi.removed_at is null and mi.plan_id = p.id),
    coalesce(p.planned_for::timestamptz, p.created_at), false, '{}'::text[], null::timestamptz, null::text, null::text
  from release_plans p
  left join application_release_services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id
  left join elements ap on ap.tenant_id = p.tenant_id and ap.id = p.application_id and ap.deleted_at is null
  left join spaces aps on aps.tenant_id = ap.tenant_id and aps.id = ap.space_id
  left join ext_application xa on xa.tenant_id = ap.tenant_id and xa.element_id = ap.id
  left join spaces sp on sp.tenant_id = p.tenant_id and sp.id = p.space_id
  left join environments en on en.tenant_id = p.tenant_id and lower(en.name) = p.environment
  left join changes c on c.tenant_id = p.tenant_id and c.id = p.change_id
  left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
  left join spaces rs on rs.tenant_id = re.tenant_id and rs.id = re.space_id
  where p.release_id is null and (p.service_id is null or sv.id is not null)
    and not exists (select 1 from elements hap where hap.tenant_id = p.tenant_id and hap.id in (p.application_id, sv.application_element_id)
      and hap.confidential_root_id is not null and not conf_viewer_ok(hap.confidential_root_id))
)
select kind, id, version, service, application, app_code, app_key, space, environment, production, status, at, planned_for,
  change_number, request_key, request_title, plan_id, manual_items, coalesce(is_cur, false) as is_cur, running_in, manual_at, manual_by, manual_reason,
  count(*) over () as total
from x
where (sqlc.arg(change)::text = '' or upper(change_number) = upper(sqlc.arg(change)::text) or (not sqlc.arg(exact)::bool and strpos(upper(coalesce(change_number, '')), upper(sqlc.arg(change)::text)) > 0) or upper(coalesce(request_key, '')) = upper(sqlc.arg(change)::text))
  and (sqlc.arg(environment)::text = '' or lower(environment) = lower(sqlc.arg(environment)::text) or sqlc.arg(environment)::text in (select lower(n) from unnest(running_in) n))
  and ((sqlc.arg(status)::text = '' and status <> 'cancelled') or status = sqlc.arg(status)::text)
  and (sqlc.arg(application)::text = '' or upper(app_key) = upper(sqlc.arg(application)::text) or lower(app_code) = lower(sqlc.arg(application)::text))
  and (sqlc.arg(search)::text = '' or strpos(lower(concat_ws(' ', version, service, application, app_code, change_number, request_key)), lower(sqlc.arg(search)::text)) > 0)
order by case when not sqlc.arg(descending)::bool and sqlc.arg(sort)::text = 'application' then lower(coalesce(nullif(application, ''), nullif(space, ''))) end asc nulls last,
  case when sqlc.arg(descending)::bool and sqlc.arg(sort)::text = 'application' then lower(coalesce(nullif(application, ''), nullif(space, ''))) end desc nulls last,
  case when sqlc.arg(sort)::text = 'date' then extract(epoch from coalesce(at, planned_for::timestamptz)) * case when sqlc.arg(descending)::bool then -1 else 1 end end asc nulls last,
  case sqlc.arg(sort)::text when 'status' then array_position(array['planned', 'published', 'released', 'production', 'cancelled'], status) when 'manual' then manual_items end
    * case when sqlc.arg(descending)::bool then -1 else 1 end asc nulls last,
  (status = 'planned') desc, sort_at desc nulls last, version, kind, id
limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;
