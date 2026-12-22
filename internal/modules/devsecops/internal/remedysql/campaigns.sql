-- name: CampaignByRef :one
select c.id, c.number, c.title, c.cve, c.package, c.due_at, c.initial_due_at, c.reference_at, c.reference_due_at, c.reference_rule,
	c.owner_id, om.display_name as owner_name, c.status, cm.display_name as created_by_name, c.created_at,
	c.closed_at, xm.display_name as closed_by_name, c.close_note, c.recipe_id, c.upstream_service_id, us.name as upstream_name, c.upstream_package, c.upstream_version
from vuln_campaigns c
left join members om on om.tenant_id = c.tenant_id and om.id = c.owner_id
left join members cm on cm.tenant_id = c.tenant_id and cm.id = c.created_by
left join members xm on xm.tenant_id = c.tenant_id and xm.id = c.closed_by
left join services us on us.tenant_id = c.tenant_id and us.id = c.upstream_service_id
where (c.id::text = sqlc.arg(ref)::text or ('CMP-' || c.number) = upper(sqlc.arg(ref)::text))
  -- Una campagna su una CVE presente solo in applicazioni riservate nascoste a chi legge non esiste.
  and not (exists (select 1 from findings cf where cf.cve = c.cve)
	and not exists (select 1 from findings cf where cf.cve = c.cve and not exists (select 1 from elements hx where hx.id in (cf.application_element_id, (select hs.application_element_id from services hs where hs.id = cf.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))));

-- name: ListCampaigns :many
select c.id, c.number, c.title, c.cve, c.package, c.due_at, c.initial_due_at, c.reference_at, c.reference_due_at, c.reference_rule,
	c.owner_id, om.display_name as owner_name, c.status, cm.display_name as created_by_name, c.created_at,
	c.closed_at, xm.display_name as closed_by_name, c.close_note, c.recipe_id, c.upstream_service_id, us.name as upstream_name, c.upstream_package, c.upstream_version
from vuln_campaigns c
left join members om on om.tenant_id = c.tenant_id and om.id = c.owner_id
left join members cm on cm.tenant_id = c.tenant_id and cm.id = c.created_by
left join members xm on xm.tenant_id = c.tenant_id and xm.id = c.closed_by
left join services us on us.tenant_id = c.tenant_id and us.id = c.upstream_service_id
where (sqlc.arg(status)::text = '' or c.status = sqlc.arg(status)::text) and (sqlc.arg(cve)::text = '' or c.cve = sqlc.arg(cve)::text)
  and not (exists (select 1 from findings cf where cf.cve = c.cve)
	and not exists (select 1 from findings cf where cf.cve = c.cve and not exists (select 1 from elements hx where hx.id in (cf.application_element_id, (select hs.application_element_id from services hs where hs.id = cf.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))))
order by c.status = 'closed', case when c.status = 'open' then c.due_at end, c.closed_at desc nulls last, c.number desc
limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;

-- name: CountCampaigns :one
select count(*) from vuln_campaigns c
where (sqlc.arg(status)::text = '' or c.status = sqlc.arg(status)::text) and (sqlc.arg(cve)::text = '' or c.cve = sqlc.arg(cve)::text)
  and not (exists (select 1 from findings cf where cf.cve = c.cve)
	and not exists (select 1 from findings cf where cf.cve = c.cve and not exists (select 1 from elements hx where hx.id in (cf.application_element_id, (select hs.application_element_id from services hs where hs.id = cf.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))));

-- name: CampaignFindings :many
select f.id, f.service_id::uuid as service_id, f.stage, f.severity, f.due_at, f.first_seen, coalesce(f.package, '')::text as package
from findings f
where f.service_id is not null and f.severity <> 'info' and f.category = 'vulnerability'
  and not exists (select 1 from services sa where sa.tenant_id = f.tenant_id and sa.id = f.service_id and sa.archived_at is not null)
  and not exists (select 1 from elements hx where hx.id in (f.application_element_id, (select hs.application_element_id from services hs where hs.id = f.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and (sqlc.arg(cve)::text = '' or f.cve = sqlc.arg(cve)::text or sqlc.arg(cve)::text = any(f.aliases))
  and (sqlc.arg(package)::text = '' or lower(coalesce(f.package, '')) = lower(sqlc.arg(package)::text))
  and (f.stage in ('open','taken','in_progress','resolved','exception','not_affected')
       or f.first_seen >= sqlc.arg(since) or f.closed_at >= sqlc.arg(since) - interval '30 days');

-- name: CampaignServices :many
select sv.id, sv.name, sv.application_element_id, ae.ref as application_ref, ae.title as application_title, t.name as team_name, coalesce(a.origin, 'internal')::text as origin
from services sv
left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
left join ext_application a on a.tenant_id = sv.tenant_id and a.element_id = sv.application_element_id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where sv.id = any(sqlc.arg(service_ids)::uuid[]);

-- name: CampaignFixes :many
select fa.id, ('FX-' || fa.number)::text as code, fa.service_id, fa.status, fa.verdict,
	(fa.status not in ('failed','abandoned','withdrawn') and not fa.rejected and fa.verdict <> 'green'
		and array_position(array['green','yellow','red'], fa.verdict) > array_position(array['green','yellow','red'], fa.approved_level)) as pending,
	fa.rejected, fa.url, fa.version,
	coalesce((select array_agg(distinct ch.strategy) from fix_attempt_changes ch where ch.tenant_id = fa.tenant_id and ch.attempt_id = fa.id and ch.strategy <> 'undeclared'), '{}')::text[] as strategies,
	fa.first_at
from fix_attempts fa
where fa.service_id = any(sqlc.arg(service_ids)::uuid[]) and fa.status not in ('failed','abandoned','withdrawn')
  and not exists (select 1 from elements hx where hx.id in (fa.application_element_id, (select hs.application_element_id from services hs where hs.id = fa.service_id))
	and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id))
  and (exists (select 1 from fix_attempt_findings ff where ff.tenant_id = fa.tenant_id and ff.attempt_id = fa.id and ff.finding_id = any(sqlc.arg(finding_ids)::uuid[]))
       or (sqlc.arg(cve)::text <> '' and sqlc.arg(cve)::text = any(fa.fixed)))
order by fa.first_at;

-- name: UpstreamUsers :many
select distinct s.service_id::uuid as service_id from
	(select distinct on (service_id) service_id, id from sboms where service_id = any(sqlc.arg(service_ids)::uuid[]) order by service_id, received_at desc) s
join sbom_components sc on sc.tenant_id = app_tenant() and sc.sbom_id = s.id
join components co on co.tenant_id = sc.tenant_id and co.id = sc.component_id
where lower(co.name) = lower(sqlc.arg(package)::text);

-- name: UpstreamReleaseAt :one
select case when true then min(at) end as released_at from (
	select released_at as at from releases where service_id = sqlc.arg(service_id)::uuid and lower(version) = lower(sqlc.arg(version)::text)
	union all select coalesce(released_at, updated_at) from fix_attempts where service_id = sqlc.arg(service_id)::uuid and status = 'released' and lower(version) = lower(sqlc.arg(version)::text)) x;

-- name: FixReleasedAt :one
select coalesce(released_at, updated_at) from fix_attempts where id = sqlc.arg(id);

-- name: MemberExists :one
select exists (select 1 from members where id::text = sqlc.arg(id)::text);

-- name: MemberIDByText :one
select id::text from members where id::text = sqlc.arg(id)::text;

-- name: InsertCampaign :one
insert into vuln_campaigns (tenant_id, id, number, title, cve, package, recipe_id, due_at, initial_due_at, reference_at, reference_due_at, reference_rule, owner_id, upstream_service_id,
	upstream_package, upstream_version, created_by, created_at)
values (app_tenant(), sqlc.arg(id), (select coalesce(max(number), 0) + 1 from vuln_campaigns), sqlc.arg(title), sqlc.arg(cve), sqlc.arg(package), sqlc.narg(recipe_id),
	sqlc.arg(due_at), sqlc.arg(due_at), sqlc.arg(reference_at), sqlc.arg(reference_due_at), sqlc.arg(reference_rule), sqlc.narg(owner_id), sqlc.narg(upstream_service_id),
	sqlc.arg(upstream_package), sqlc.arg(upstream_version), sqlc.narg(created_by), sqlc.arg(created_at))
returning number;

-- name: InsertCampaignEvents :exec
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
select app_tenant(), f.id, sqlc.arg(at), sqlc.narg(actor_id)::uuid, 'campaign', f.stage, f.stage, sqlc.arg(note)::text from findings f
where f.id = any(sqlc.arg(finding_ids)::uuid[]) and f.stage in ('open','taken','in_progress','resolved');

-- name: CloseCampaign :exec
update vuln_campaigns set status = 'closed', closed_at = sqlc.arg(at), closed_by = sqlc.narg(actor_id), close_note = sqlc.arg(note) where id = sqlc.arg(id);

-- name: SetCampaignTitle :exec
update vuln_campaigns set title = sqlc.arg(title) where id = sqlc.arg(id);

-- name: SetCampaignDue :exec
update vuln_campaigns set due_at = sqlc.arg(due_at) where id = sqlc.arg(id);

-- name: SetCampaignOwner :exec
update vuln_campaigns set owner_id = sqlc.arg(owner_id) where id = sqlc.arg(id);
