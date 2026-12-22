-- name: FindingsReservedFor :many
select f.id::text from findings f
left join ext_application a on a.tenant_id = f.tenant_id and a.element_id = f.application_element_id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
where f.id = any(sqlc.arg(ids)::uuid[]) and (sqlc.arg(action)::text = 'false_positive' or f.severity = 'critical')
  and t.manager_id is distinct from sqlc.narg(manager_id)::uuid;

-- name: CloseFindingsGoneFromReports :exec
with old as (select id, stage from findings where service_id = sqlc.arg(service_id)::uuid and status = 'fixed'
               and stage in ('open','taken','in_progress','resolved') for update),
upd as (update findings f set stage = 'closed', closed_at = coalesce(f.closed_at, sqlc.arg(at)::pg_catalog.timestamptz), closed_reason = 'auto', exception_id = null
        from old where f.id = old.id returning f.id, old.stage as from_stage)
insert into vuln_events (tenant_id, finding_id, at, kind, from_stage, to_stage, note)
select app_tenant(), id, sqlc.arg(at)::pg_catalog.timestamptz, 'closed_auto', from_stage, 'closed', 'Non compare più nei report della versione seguita' from upd;

-- name: ReopenFindingsBackInReports :exec
with old as (select id, stage from findings where service_id = sqlc.arg(service_id)::uuid and status = 'open' and stage = 'closed' for update),
upd as (update findings f set stage = 'open', closed_at = null, closed_reason = null, notice_level = 0
        from old where f.id = old.id returning f.id, old.stage as from_stage)
insert into vuln_events (tenant_id, finding_id, at, kind, from_stage, to_stage, note)
select app_tenant(), id, sqlc.arg(at)::pg_catalog.timestamptz, 'reopened_auto', from_stage, 'open', 'È ricomparsa nei report della versione seguita' from upd;

-- name: CountFindings :one
-- Un rilievo di un'applicazione riservata che chi legge non vede non si conta: per lui non esiste.
select count(*) from findings where id = any(sqlc.arg(ids)::uuid[])
  and not exists (select 1 from elements hx where hx.id in (findings.application_element_id, (select hs.application_element_id from services hs where hs.id = findings.service_id))
  and hx.confidential_root_id is not null and not conf_viewer_ok(hx.confidential_root_id));

-- name: ActiveTeamExists :one
select exists (select 1 from org_units where id::text = sqlc.arg(id) and kind = 'team' and not archived);

-- name: AssignFindings :execrows
with old as (select id, stage from findings where id = any(sqlc.arg(ids)::uuid[]) and stage in ('open','taken','in_progress') for update),
upd as (update findings f set
    team_id = case when sqlc.arg(team)::text = '' then f.team_id when sqlc.arg(team)::text = 'auto' then f.team_id else sqlc.arg(team)::uuid end,
    team_manual = case when sqlc.arg(team)::text = '' then f.team_manual else sqlc.arg(team)::text <> 'auto' end,
    assignee_id = case when sqlc.arg(assignee)::text = '' then f.assignee_id else sqlc.arg(assignee)::uuid end,
    stage = case when sqlc.arg(assignee)::text <> '' and f.stage = 'open' then 'taken' else f.stage end,
    taken_at = case when sqlc.arg(assignee)::text <> '' then coalesce(f.taken_at, sqlc.arg(at)::pg_catalog.timestamptz) else f.taken_at end,
    notice_level = 0
  from old where f.id = old.id returning f.id, old.stage as from_stage, f.stage as to_stage)
insert into vuln_events (tenant_id, finding_id, at, actor_id, kind, from_stage, to_stage, note)
select app_tenant(), id, sqlc.arg(at)::pg_catalog.timestamptz, sqlc.narg(actor_id)::uuid, 'assign', from_stage, to_stage, sqlc.arg(note)::text from upd;

-- name: FindingApplications :many
select id::text as id, coalesce(application_element_id::text, '') as application_id from findings where id = any(sqlc.arg(ids)::uuid[]);
