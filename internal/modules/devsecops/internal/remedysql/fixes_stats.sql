-- name: FixLocks :many
select distinct c.package, sv.name as service, ('FX-' || fa.number)::text as fix, fa.status, fa.url
from fix_attempts fa join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
join fix_attempt_changes c on c.tenant_id = fa.tenant_id and c.attempt_id = fa.id and c.strategy <> 'undeclared' and c.layer = 'app'
where fa.status in ('proposed','ready','merged') and not exists (select 1 from elements hx where hx.id = sv.application_element_id
  and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and ((sqlc.arg(repository)::text <> '' and lower(coalesce(sv.repository, '')) = lower(sqlc.arg(repository)::text)) or (sqlc.arg(service)::text <> '' and lower(sv.name) = lower(sqlc.arg(service)::text)))
order by 1;

-- name: OverrideDebts :many
select sv.name, o.service_id, ae.ref as application_ref, ae.title as application_title, o.package,
	case when fa.id is null then null else 'FX-' || fa.number end as fix, o.opened_at,
	greatest(0, extract(day from (sqlc.arg(now)::pg_catalog.timestamptz - o.opened_at)))::int as days
from fix_overrides o join services sv on sv.tenant_id = o.tenant_id and sv.id = o.service_id
left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
left join fix_attempts fa on fa.tenant_id = o.tenant_id and fa.id = o.opened_by
where o.closed_at is null and not exists (select 1 from elements hx where hx.id = sv.application_element_id
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and (sqlc.arg(search)::text = '' or strpos(lower(concat_ws(' ',sv.name,o.package,ae.title,ae.ref)),lower(sqlc.arg(search)::text))>0)
order by o.opened_at,o.service_id,o.package
limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;

-- name: CountOverrideDebts :one
select count(*) from fix_overrides o join services sv on sv.tenant_id = o.tenant_id and sv.id = o.service_id
left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
where o.closed_at is null and not exists (select 1 from elements hx where hx.id = sv.application_element_id
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and (sqlc.arg(search)::text = '' or strpos(lower(concat_ws(' ',sv.name,o.package,ae.title,ae.ref)),lower(sqlc.arg(search)::text))>0)
  and sqlc.arg(now)::pg_catalog.timestamptz is not null;

-- name: FixStats :one
select count(*) filter (where fa.first_at >= sqlc.arg(now)::pg_catalog.timestamptz - make_interval(days => sqlc.arg(days)::int)) as total,
	count(*) filter (where fa.first_at >= sqlc.arg(now)::pg_catalog.timestamptz - make_interval(days => sqlc.arg(days)::int) and fa.verdict = 'green') as green,
	count(*) filter (where fa.first_at >= sqlc.arg(now)::pg_catalog.timestamptz - make_interval(days => sqlc.arg(days)::int) and fa.verdict = 'yellow') as yellow,
	count(*) filter (where fa.first_at >= sqlc.arg(now)::pg_catalog.timestamptz - make_interval(days => sqlc.arg(days)::int) and fa.verdict = 'red') as red,
	count(*) filter (where fa.withdrawn_at >= sqlc.arg(now)::pg_catalog.timestamptz - make_interval(days => sqlc.arg(days)::int)) as withdrawn,
	count(*) filter (where (fa.status not in ('failed','abandoned','withdrawn') and not fa.rejected and fa.verdict <> 'green'
	and array_position(array['green','yellow','red'], fa.verdict) > array_position(array['green','yellow','red'], fa.approved_level))) as pending,
	(select count(*) from fix_overrides o join services sv on sv.tenant_id = o.tenant_id and sv.id = o.service_id where o.closed_at is null
	and not exists (select 1 from elements hx where hx.id = sv.application_element_id
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))) as override_debts
from fix_attempts fa
where not exists (select 1 from elements hx where hx.id in (fa.application_element_id, (select hs.application_element_id from services hs where hs.id = fa.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id));

-- name: PendingFixesFor :many
select fa.service_id, ('FX-' || fa.number || ' (' || case fa.verdict when 'red' then 'rossa' else 'gialla' end || ', ' ||
	  case when fa.rejected then 'respinta' else 'aspetta la firma' end || ')')::text as text
from fix_attempts fa join unnest(sqlc.arg(service_ids)::uuid[], sqlc.arg(versions)::text[]) v(sid, ver) on v.sid = fa.service_id and v.ver <> '' and lower(fa.version) = lower(v.ver)
where fa.status not in ('failed','abandoned','withdrawn') and fa.verdict <> 'green'
  and (fa.rejected or array_position(array['green','yellow','red'], fa.verdict) > array_position(array['green','yellow','red'], fa.approved_level))
order by fa.number;
