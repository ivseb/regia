-- name: Settings :one
select checklist_template, due_days_before, notice_days from sectest_settings;

-- name: SaveSettings :exec
insert into sectest_settings (tenant_id, checklist_template, due_days_before, notice_days) values (app_tenant(), sqlc.arg(checklist_template), sqlc.arg(due_days_before), sqlc.arg(notice_days))
on conflict (tenant_id) do update set checklist_template = excluded.checklist_template, due_days_before = excluded.due_days_before,
  notice_days = excluded.notice_days, updated_at = now();

-- name: CadenceRows :many
select kind, criticality, months from sectest_cadence order by kind, array_position(array['low','medium','high','critical'], criticality);

-- name: ClearCadence :exec
delete from sectest_cadence;

-- name: SaveCadence :exec
insert into sectest_cadence (tenant_id, kind, criticality, months) values (app_tenant(), sqlc.arg(kind), sqlc.arg(criticality), sqlc.arg(months))
on conflict (tenant_id, kind, criticality) do update set months = excluded.months;

-- name: CadenceTenants :many
-- Le organizzazioni con una ripetizione configurata; si legge fuori da una transazione di tenant.
select distinct tenant_id::text from sectest_cadence where months > 0;

-- name: RecordNotice :execrows
insert into sectest_notices (tenant_id, application_element_id, kind, due_on) values (app_tenant(), sqlc.arg(application_id), sqlc.arg(kind), sqlc.arg(due_on)::text::date) on conflict do nothing;

-- name: NoticeRecipients :many
-- Il referente del team proprietario dell'applicazione e chi fa sicurezza (devsecops.vuln).
select t.manager_id::text from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
  where a.element_id = sqlc.arg(application_id) and t.manager_id is not null
union
select m.id::text from members m where m.status = 'active' and exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
  where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and 'devsecops.vuln' = any(r.permissions) and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))));

-- name: DueRows :many
-- Per ogni applicazione e tipo con una ripetizione configurata: l'ultimo test concluso e quello già prenotato.
select e.id::text as id, e.ref::text as ref, coalesce(a.code, '')::text as code, e.title, a.criticality, c.kind, c.months,
  case when true then lt.ref end as last_ref, case when true then lt.concluded_at end as last_concluded_at, case when true then lt.outcome end as last_outcome,
  case when true then bk.id end as booked_id, case when true then bk.ref end as booked_ref, case when true then bk.title end as booked_title
from ext_application a
join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join sectest_cadence c on c.tenant_id = a.tenant_id and c.criticality = a.criticality and c.months > 0
left join lateral (select t.ref, x.concluded_at, x.outcome from ext_security_test x
  join elements t on t.tenant_id = x.tenant_id and t.id = x.element_id and t.deleted_at is null
  where x.tenant_id = a.tenant_id and x.kind = c.kind and a.element_id = any(x.application_ids) and x.stage = 'concluded'
  order by x.concluded_at desc limit 1) lt on true
left join lateral (select t.id, t.ref, t.title from ext_security_test x
  join elements t on t.tenant_id = x.tenant_id and t.id = x.element_id and t.deleted_at is null
  where x.tenant_id = a.tenant_id and x.kind = c.kind and a.element_id = any(x.application_ids) and x.stage in ('requested','preparing','planned','running')
  order by t.number desc limit 1) bk on true
where coalesce(a.lifecycle, '') <> 'retired' and (sqlc.arg(app_id)::text = '' or a.element_id::text = sqlc.arg(app_id)::text) and (sqlc.arg(kind)::text = '' or c.kind = sqlc.arg(kind)::text)
order by e.ref, c.kind;

-- name: AlreadyBooked :one
select exists (select 1 from ext_security_test where kind = sqlc.arg(kind) and sqlc.arg(application_id)::uuid = any(application_ids)
  and stage in ('requested','preparing','planned','running'));
