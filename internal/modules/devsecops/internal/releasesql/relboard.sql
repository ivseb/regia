-- name: RelChanges :many
select c.id::text, c.number, c.title, c.provisional, (c.kind = 'version')::boolean as own, c.aliases, re.ref as request_key, re.title as request_title, coalesce(ro.name, '')::text as request_state,
	case when true then (select max(rc.generated_at) from release_certifications rc where rc.change_id = c.id) end as certified_at,
	case when true then (select m.display_name from release_certifications rc join members m on m.tenant_id = rc.tenant_id and m.id = rc.generated_by
		where rc.change_id = c.id order by rc.version desc limit 1) end as certified_by
from changes c
left join elements re on re.tenant_id = c.tenant_id and re.id = c.request_element_id and re.deleted_at is null and (re.confidential_root_id is null or conf_viewer_ok(re.confidential_root_id))
left join options ro on ro.tenant_id = re.tenant_id and ro.id = re.state_id
where c.id = any(sqlc.arg(ids)::uuid[]);

-- name: RelCertifiedVersions :many
select distinct on (rc.change_id) rc.change_id::text as change_id,
	coalesce((select jsonb_agg(jsonb_build_object('s', x->>'service', 'v', x->>'version')) from jsonb_array_elements(coalesce(rc.snapshot->'releases', '[]'::jsonb)) x), '[]'::jsonb)::jsonb as releases,
	coalesce((select jsonb_agg(x->>'version') from jsonb_array_elements(coalesce(rc.snapshot->'plans', '[]'::jsonb)) x), '[]'::jsonb)::jsonb as plans
from release_certifications rc where rc.change_id = any(sqlc.arg(ids)::uuid[]) order by rc.change_id, rc.version desc;

-- name: RelTestedVersions :many
select c.id::text as change_id, s.application_element_id::text as application_id, s.release
from changes c
join test_sets s on s.tenant_id = c.tenant_id and (s.change_number = c.number or s.change_number = any(c.aliases))
left join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
where c.id = any(sqlc.arg(ids)::uuid[]) and s.application_element_id is not null and s.release <> ''
	and test_origin_counts(s.origin, s.application_element_id) and not test_set_superseded(s.origin, s.source_key)
group by c.id, s.application_element_id, s.release
having bool_and(i.id is not null and i.status in ('passed', 'na') and s.acceptance_status in ('none', 'signed'))
	and bool_or(i.status = 'passed');

-- name: RecentCertifications :many
select distinct on (rc.change_id) c.id::text, c.number, c.title, (c.kind = 'version')::boolean as own_version, rc.version, rc.generated_at, m.display_name
from release_certifications rc join changes c on c.tenant_id = rc.tenant_id and c.id = rc.change_id
left join members m on m.tenant_id = rc.tenant_id and m.id = rc.generated_by
order by rc.change_id, rc.version desc;

-- name: CertifiedComponents :many
select distinct rc.change_id::text as change_id, sv.name, r.version from release_changes rc join releases r on r.id = rc.release_id
join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
where rc.change_id = any(sqlc.arg(ids)::uuid[])
  and not exists (select 1 from elements hap where hap.tenant_id = sv.tenant_id and hap.id = sv.application_element_id
    and hap.confidential_root_id is not null and not conf_viewer_ok(hap.confidential_root_id))
order by 2, 3;

-- name: HiddenCertChanges :many
-- I change, fra quelli indicati, che hanno rilasci o piani di un'applicazione riservata che chi legge non vede.
select distinct x.change_id from (
  select rc.change_id::text as change_id, sv.application_element_id as app_id
  from release_changes rc join releases r on r.tenant_id = rc.tenant_id and r.id = rc.release_id
  join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
  where rc.change_id = any(sqlc.arg(ids)::uuid[])
  union all
  select p.change_id::text, p.application_id from release_plans p where p.change_id = any(sqlc.arg(ids)::uuid[])
  union all
  select p.change_id::text, sv.application_element_id from release_plans p join services sv on sv.tenant_id = p.tenant_id and sv.id = p.service_id
  where p.change_id = any(sqlc.arg(ids)::uuid[])
) x join elements ap on ap.id = x.app_id and ap.confidential_root_id is not null and not conf_viewer_ok(ap.confidential_root_id);

-- name: CertifyReleaseInfo :one
select sv.id::text as service_id, sv.name, r.version,
	case when true then (select c.number from release_changes rc join changes c on c.id = rc.change_id where rc.release_id = r.id order by (c.kind = 'change') desc, c.created_at desc limit 1) end as change_number
from releases r join application_release_services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id where r.id::text = sqlc.arg(release_id)::text;

-- name: MarkChangeAsVersion :exec
update changes set kind = 'version' where id = $1;

-- name: AttachVersionChange :exec
update releases set change_id = sqlc.arg(change_id)::uuid where service_id = sqlc.arg(service_id)::uuid and lower(version) = lower(sqlc.arg(version)::text) and change_id is null;
