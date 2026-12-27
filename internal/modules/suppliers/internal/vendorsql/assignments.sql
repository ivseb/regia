-- name: AssignmentsOfSupplier :many
-- Gli affidamenti di un fornitore, quelli in corso per primi.
select sa.id::text as id, s.id::text as supplier_id, s.name as supplier, e.id::text as application_id, e.ref::text as application_key, e.title as application,
  to_char(sa.valid_from, 'YYYY-MM-DD')::text as starts_on, to_char(sa.expires_at, 'YYYY-MM-DD')::text as ends_on,
  coalesce(sa.reason, '')::text as note, g.display_name as granted_by, sa.created_at, sa.revoked_at, rv.display_name as revoked_by, coalesce(sa.revoke_reason, '')::text as revoke_note,
  (case when sa.revoked_at is not null then 'revoked'
        when now() < sa.valid_from then 'scheduled'
        when now() >= sa.expires_at then 'expired' else 'active' end)::text as state
from role_assignments sa
join org_units s on s.tenant_id = sa.tenant_id and s.id = sa.holder_unit_id
join elements e on e.tenant_id = sa.tenant_id and e.id = sa.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members g on g.tenant_id = sa.tenant_id and g.id = sa.granted_by
left join members rv on rv.tenant_id = sa.tenant_id and rv.id = sa.revoked_by
where sa.role_id = (select id from roles where key = 'supplier') and sa.holder_unit_id = sqlc.arg(supplier_id) order by sa.revoked_at is not null, sa.expires_at desc, lower(e.title);

-- name: AssignmentByID :many
-- Un affidamento; se non esiste la lista è vuota.
select sa.id::text as id, s.id::text as supplier_id, s.name as supplier, e.id::text as application_id, e.ref::text as application_key, e.title as application,
  to_char(sa.valid_from, 'YYYY-MM-DD')::text as starts_on, to_char(sa.expires_at, 'YYYY-MM-DD')::text as ends_on,
  coalesce(sa.reason, '')::text as note, g.display_name as granted_by, sa.created_at, sa.revoked_at, rv.display_name as revoked_by, coalesce(sa.revoke_reason, '')::text as revoke_note,
  (case when sa.revoked_at is not null then 'revoked'
        when now() < sa.valid_from then 'scheduled'
        when now() >= sa.expires_at then 'expired' else 'active' end)::text as state
from role_assignments sa
join org_units s on s.tenant_id = sa.tenant_id and s.id = sa.holder_unit_id
join elements e on e.tenant_id = sa.tenant_id and e.id = sa.element_id
left join members g on g.tenant_id = sa.tenant_id and g.id = sa.granted_by
left join members rv on rv.tenant_id = sa.tenant_id and rv.id = sa.revoked_by
where sa.role_id = (select id from roles where key = 'supplier') and sa.id = sqlc.arg(id);

-- name: AssignmentsOfApplication :many
-- Gli affidamenti di un'applicazione, indicata per identificativo o chiave.
select sa.id::text as id, s.id::text as supplier_id, s.name as supplier, e.id::text as application_id, e.ref::text as application_key, e.title as application,
  to_char(sa.valid_from, 'YYYY-MM-DD')::text as starts_on, to_char(sa.expires_at, 'YYYY-MM-DD')::text as ends_on,
  coalesce(sa.reason, '')::text as note, g.display_name as granted_by, sa.created_at, sa.revoked_at, rv.display_name as revoked_by, coalesce(sa.revoke_reason, '')::text as revoke_note,
  (case when sa.revoked_at is not null then 'revoked'
        when now() < sa.valid_from then 'scheduled'
        when now() >= sa.expires_at then 'expired' else 'active' end)::text as state
from role_assignments sa
join org_units s on s.tenant_id = sa.tenant_id and s.id = sa.holder_unit_id
join elements e on e.tenant_id = sa.tenant_id and e.id = sa.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members g on g.tenant_id = sa.tenant_id and g.id = sa.granted_by
left join members rv on rv.tenant_id = sa.tenant_id and rv.id = sa.revoked_by
where sa.role_id = (select id from roles where key = 'supplier') and (sa.element_id::text = sqlc.arg(app)::text or sa.element_id = (select element_ref_id(sqlc.arg(app)::text))) order by sa.revoked_at is not null, sa.expires_at desc;

-- name: ActiveAssignments :many
-- Gli affidamenti in corso di tutti i fornitori.
select sa.id::text as id, s.id::text as supplier_id, s.name as supplier, e.id::text as application_id, e.ref::text as application_key, e.title as application,
  to_char(sa.valid_from, 'YYYY-MM-DD')::text as starts_on, to_char(sa.expires_at, 'YYYY-MM-DD')::text as ends_on,
  coalesce(sa.reason, '')::text as note, g.display_name as granted_by, sa.created_at, sa.revoked_at, rv.display_name as revoked_by, coalesce(sa.revoke_reason, '')::text as revoke_note,
  (case when sa.revoked_at is not null then 'revoked'
        when now() < sa.valid_from then 'scheduled'
        when now() >= sa.expires_at then 'expired' else 'active' end)::text as state
from role_assignments sa
join org_units s on s.tenant_id = sa.tenant_id and s.id = sa.holder_unit_id
join elements e on e.tenant_id = sa.tenant_id and e.id = sa.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members g on g.tenant_id = sa.tenant_id and g.id = sa.granted_by
left join members rv on rv.tenant_id = sa.tenant_id and rv.id = sa.revoked_by
where sa.role_id = (select id from roles where key = 'supplier') and sa.revoked_at is null and sa.expires_at > now() order by lower(s.name), lower(e.title);

-- name: Assign :one
insert into role_assignments (tenant_id, role_id, holder_unit_id, element_id, valid_from, expires_at, origin, reason, granted_by)
values (app_tenant(), (select id from roles where key = 'supplier'), sqlc.arg(supplier_id), sqlc.arg(application_id), sqlc.arg(starts_on)::text::date::timestamptz, sqlc.arg(ends_on)::text::date::timestamptz, 'manual',
  nullif(sqlc.arg(note)::text, ''), nullif(sqlc.arg(granted_by)::text, '')::uuid)
returning id::text;

-- name: RevokeAssignment :one
update role_assignments set revoked_at = now(), revoked_by = nullif(sqlc.arg(revoked_by)::text, '')::uuid, revoke_reason = nullif(sqlc.arg(note)::text, ''),
  expires_at = greatest(valid_from, least(expires_at, now()))
where role_id = (select id from roles where key = 'supplier') and id::text = sqlc.arg(id)::text and revoked_at is null returning id::text as id, holder_unit_id::text as supplier_id, element_id::text as application_id;

-- name: Perimeter :many
select id::text from perimeter_apps(sqlc.arg(member_id)::uuid) as id;

-- name: PortalApps :many
-- Le applicazioni del perimetro con le vulnerabilità aperte per gravità.
with apps as (select perimeter_apps(sqlc.arg(member_id)::uuid) as id),
ends as (select sa.element_id as id, to_char(max(sa.expires_at), 'YYYY-MM-DD') as ends_on
         from role_assignments sa join unit_members sm on sm.tenant_id = sa.tenant_id and sm.unit_id = sa.holder_unit_id
         where sa.role_id = (select id from roles where key = 'supplier') and sm.member_id = sqlc.arg(member_id)::uuid and assignment_active(sa.valid_from, sa.expires_at)
         group by 1)
select e.id::text as id, e.ref::text as key, e.title, a.criticality, t.name as team, coalesce(en.ends_on, '')::text as ends_on,
  (count(f.id) filter (where f.severity = 'critical'))::int as critical, (count(f.id) filter (where f.severity = 'high'))::int as high,
  (count(f.id) filter (where f.severity = 'medium'))::int as medium, (count(f.id) filter (where f.severity = 'low'))::int as low,
  (count(f.id) filter (where f.due_at < now()))::int as overdue, case when true then min(f.due_at) end as next_due
from apps join elements e on e.id = apps.id and e.deleted_at is null
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
left join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
left join ends en on en.id = e.id
left join findings f on f.tenant_id = e.tenant_id and f.application_element_id = e.id
     and f.stage in ('open', 'taken', 'in_progress') and f.severity <> 'info'
group by e.id, e.ref, e.title, a.criticality, t.name, en.ends_on
order by lower(e.title);

-- name: CountFindingsInPerimeter :one
select count(*) from findings f where f.id::text = any(sqlc.arg(ids)::text[])
  and f.application_element_id in (select perimeter_apps(sqlc.arg(member_id)::uuid));
