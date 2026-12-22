-- name: BIADetail :one
select x.capability_id, c.ref::text as ref, c.title, x.impacts, x.critical, x.critical_reason,
  x.mtpd_minutes, x.rto_minutes, x.rpo_minutes, x.notes, x.settings_version
from ext_bia x join elements c on c.tenant_id = x.tenant_id and c.id = x.capability_id
join spaces s on s.tenant_id = c.tenant_id and s.id = c.space_id where x.element_id = sqlc.arg(element_id);

-- name: MemberName :one
select display_name from members where id = sqlc.arg(id);

-- name: BIAVersions :many
select bv.version, bv.approved_at, m.display_name as approved_by, bv.mtpd_minutes, bv.rto_minutes, bv.rpo_minutes, bv.critical, bv.settings_version
from bia_versions bv left join members m on m.tenant_id = bv.tenant_id and m.id = bv.approved_by
where bv.bia_id = sqlc.arg(bia_id) order by bv.version desc;

-- name: ExistingBIA :one
select e.ref::text from ext_bia x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where x.capability_id = sqlc.arg(capability_id) and coalesce(o.category, '') <> 'cancelled' limit 1;

-- name: InsertBIA :exec
insert into ext_bia (tenant_id, element_id, capability_id, settings_version) values (app_tenant(), sqlc.arg(element_id), sqlc.arg(capability_id), sqlc.arg(settings_version));

-- name: AddPreparer :exec
insert into bia_preparers(tenant_id, bia_id, member_id) values (app_tenant(), sqlc.arg(bia_id), sqlc.arg(member_id)) on conflict do nothing;

-- name: ClearPreparers :exec
delete from bia_preparers where bia_id = sqlc.arg(bia_id);

-- name: UpdateBIA :exec
update ext_bia set
  impacts = coalesce(sqlc.narg(impacts)::jsonb, impacts),
  critical = case when sqlc.arg(critical_set)::bool then sqlc.narg(critical)::bool else critical end,
  critical_reason = coalesce(sqlc.narg(critical_reason)::text, critical_reason),
  mtpd_minutes = case when sqlc.arg(mtpd_set)::bool then sqlc.narg(mtpd)::int else mtpd_minutes end,
  rto_minutes = case when sqlc.arg(rto_set)::bool then sqlc.narg(rto)::int else rto_minutes end,
  rpo_minutes = case when sqlc.arg(rpo_set)::bool then sqlc.narg(rpo)::int else rpo_minutes end,
  notes = coalesce(sqlc.narg(notes)::text, notes),
  settings_version = sqlc.arg(settings_version)
where element_id = sqlc.arg(element_id);

-- name: TouchElement :exec
update elements set version = version + 1, updated_at = now(), updated_by = sqlc.narg(updated_by) where id = sqlc.arg(id);

-- name: BIAForGuard :one
select impacts, rto_minutes, rpo_minutes from ext_bia where element_id = sqlc.arg(element_id);

-- name: BIASnapshot :one
select jsonb_build_object('impacts', impacts, 'critical', critical, 'critical_reason', critical_reason,
    'mtpd_minutes', mtpd_minutes, 'rto_minutes', rto_minutes, 'rpo_minutes', rpo_minutes, 'notes', notes,
    'config', (select config from continuity_settings))::jsonb as snapshot,
  critical, mtpd_minutes, rto_minutes, rpo_minutes, settings_version
from ext_bia where element_id = sqlc.arg(element_id);

-- name: InsertBIAVersion :one
insert into bia_versions (tenant_id, bia_id, version, snapshot, critical, mtpd_minutes, rto_minutes, rpo_minutes, settings_version, approved_by)
values (app_tenant(), sqlc.arg(bia_id), coalesce((select max(version) from bia_versions where bia_id = sqlc.arg(bia_id)), 0) + 1, sqlc.arg(snapshot), sqlc.arg(critical),
  sqlc.narg(mtpd)::int, sqlc.narg(rto)::int, sqlc.narg(rpo)::int, sqlc.arg(settings_version), sqlc.narg(approved_by)) returning version;

-- name: IsPreparer :one
select (exists(select 1 from bia_preparers where bia_id = sqlc.arg(bia_id)::uuid and member_id::text = sqlc.arg(member_id)::text)
  or (not exists(select 1 from bia_versions where bia_id = sqlc.arg(bia_id)::uuid) and exists(select 1 from elements where id = sqlc.arg(bia_id)::uuid and created_by::text = sqlc.arg(member_id)::text)))::bool as preparer;

-- name: BIAFacts :one
select critical, mtpd_minutes, rto_minutes, rpo_minutes from ext_bia where element_id = sqlc.arg(element_id);
