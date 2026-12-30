-- name: OptionNames :many
select id::text as id, name from options where id::text = any(sqlc.arg(ids)::text[]);

-- name: CountRequirementCells :one
select count(*)::float8 from (
    select distinct v.requirement_id, v.impact_id from requirement_verifications v
    where v.outcome = sqlc.arg(outcome)::text and v.verified_at >= sqlc.arg(from_at) and v.verified_at < sqlc.arg(to_at)
      and (not sqlc.arg(reworked)::bool or exists (select 1 from requirement_verifications r where r.tenant_id = v.tenant_id and r.requirement_id = v.requirement_id
        and r.impact_id = v.impact_id and r.outcome = 'rejected' and r.verified_at < v.verified_at))) c;

-- name: CountProductionReleases :one
select count(*)::float8 from deployments d
join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id and e.is_production
where d.status = 'succeeded' and d.started_at >= sqlc.arg(from_at) and d.started_at < sqlc.arg(to_at)
  and (not sqlc.arg(with_incident)::bool or (d.caused_incident_element_id is not null or exists (
    select 1 from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'caused_by_change'
    join elements i on i.tenant_id = r.tenant_id and i.id = r.source_id and i.deleted_at is null
    where i.created_at >= d.started_at and i.created_at < d.started_at + make_interval(days => sqlc.arg(days)::int)
      and r.target_id in (
        select c.request_element_id from changes c where c.tenant_id = d.tenant_id and c.request_element_id is not null
          and (c.id = d.change_id or c.id in (select rc.change_id from release_changes rc where rc.release_id = d.release_id))
        union select unnest(d.change_element_ids)))));

-- name: CountTeams :one
select count(*)::float8 from org_units t where t.kind = 'team' and not t.archived
    and (sqlc.arg(role)::text = '' or exists (select 1 from unit_members m join members p on p.tenant_id = m.tenant_id and p.id = m.member_id
        where m.tenant_id = t.tenant_id and m.unit_id = t.id and p.job_profile = sqlc.arg(role)::text
        and (m.valid_to is null or m.valid_to >= current_date)));

-- name: JobProfileUsed :one
select exists (select 1 from members where job_profile = sqlc.arg(role)::text);

-- name: CountApplications :one
select count(*)::float8 from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where e.deleted_at is null and not e.is_draft and coalesce(a.lifecycle, '') <> 'retired'
  and (cardinality(sqlc.arg(criticality)::text[]) = 0 or a.criticality = any(sqlc.arg(criticality)::text[]))
  and (sqlc.arg(review_type)::text = '' or exists (
    select 1 from ext_review r
    join review_types rt on rt.tenant_id = r.tenant_id and rt.id = r.review_type_id and rt.key = sqlc.arg(review_type)::text
    join elements re on re.tenant_id = r.tenant_id and re.id = r.element_id and re.deleted_at is null
    where r.stage = 'concluded' and r.superseded_by is null and r.decided_at >= now() - make_interval(days => sqlc.arg(days)::int)
      and (exists (select 1 from ext_impact x where x.tenant_id = r.tenant_id and x.application_id = e.id
            and (r.impact_id = x.element_id or (r.impact_id is null and r.request_id = x.request_id)))
           or exists (select 1 from ext_work_package w where w.tenant_id = r.tenant_id and w.application_id = e.id
            and w.element_id = r.work_package_id))));
