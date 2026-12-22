-- name: IncidentRows :many
-- Gli incidenti con il segno del DPO; «incident_id» vuoto li prende tutti (fino a 500), altrimenti solo quello indicato.
select e.id::text as id, coalesce(e.ref, '') as ref, e.title, coalesce(o.name, '') as phase, coalesce(o.category, '') as phase_category,
  x.is_major, x.detected_at, x.resolved_at, mk.personal, coalesce(mk.note, '') as note, mk.notified_at, coalesce(mk.not_required, false) as not_required,
  coalesce(mk.not_required_reason, '') as not_required_reason
from ext_incident x
join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
left join privacy_incident_marks mk on mk.tenant_id = x.tenant_id and mk.incident_id = x.element_id
where (sqlc.arg(incident_id)::text = '' or e.id::text = sqlc.arg(incident_id)::text)
order by x.detected_at desc limit 500;

-- name: IncidentApplications :many
-- Le applicazioni colpite dagli incidenti indicati.
select r.source_id::text as incident_id, e.id::text as id, coalesce(e.ref, '') as ref, e.title, coalesce(a.data_classification, '') as classification
from relations r
join elements e on e.tenant_id = r.tenant_id and e.id = r.target_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where r.source_id = any(sqlc.arg(ids)::uuid[]) and r.type_id = (select id from relation_types where key = 'incident_impacts')
order by e.title;

-- name: IncidentTreatments :many
-- I trattamenti coinvolti negli incidenti indicati.
select l.incident_id::text as incident_id, t.id::text as id, t.name from privacy_incident_treatments l
join privacy_treatments t on t.tenant_id = l.tenant_id and t.id = l.treatment_id
where l.incident_id = any(sqlc.arg(ids)::uuid[]) order by lower(t.name);

-- name: CountTreatments :one
select count(*) from privacy_treatments where id = any(sqlc.arg(ids)::uuid[]);

-- name: MarkIncident :exec
insert into privacy_incident_marks (tenant_id, incident_id, personal, note, marked_by)
values (app_tenant(), sqlc.arg(incident_id), sqlc.arg(personal), sqlc.arg(note), sqlc.narg(marked_by))
on conflict (tenant_id, incident_id) do update set personal = excluded.personal, note = excluded.note, marked_by = excluded.marked_by, marked_at = now();

-- name: ClearIncidentTreatments :exec
delete from privacy_incident_treatments where incident_id = sqlc.arg(incident_id);

-- name: LinkIncidentTreatments :exec
insert into privacy_incident_treatments (tenant_id, incident_id, treatment_id)
select app_tenant(), sqlc.arg(incident_id), t from unnest(sqlc.arg(treatment_ids)::uuid[]) t;

-- name: NotifyIncident :exec
insert into privacy_incident_marks (tenant_id, incident_id, personal, notified_at, notified_by, not_required, not_required_reason, marked_by)
values (app_tenant(), sqlc.arg(incident_id), true, sqlc.narg(notified_at), sqlc.narg(member_id), sqlc.arg(not_required), sqlc.arg(reason), sqlc.narg(member_id))
on conflict (tenant_id, incident_id) do update set notified_at = excluded.notified_at, notified_by = excluded.notified_by,
  not_required = excluded.not_required, not_required_reason = excluded.not_required_reason;

-- name: FirstBreachAlert :one
-- Il primo avviso al DPO per l'incidente; nessuna riga avvisata dà un valore nullo.
select case when true then (select min(created_at) from notifications where element_id = sqlc.arg(element_id) and kind = sqlc.arg(kind) and payload ->> 'event' in (sqlc.arg(event_possible)::text, sqlc.arg(event_to_assess)::text)) end as alerted_at;

-- name: MembersWithPermission :many
-- I membri attivi con un ruolo d'organizzazione che dà il permesso (non chi ha tutto per amministrazione).
select m.id::text as id, m.display_name from members m
where m.status = 'active' and exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and sqlc.arg(permission)::text = any(r.permissions) and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))
order by lower(m.display_name);
