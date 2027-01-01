-- name: ListTreatments :many
-- I trattamenti del registro con la DPIA collegata; «id» nullo li prende tutti, «archived» comprende gli archiviati.
-- Le violazioni si contano tutte, anche quelle che chi legge non vede: eliminando il trattamento il legame si perde comunque.
select t.id::text as id, t.name, t.purpose, coalesce(t.legal_basis, '') as legal_basis, t.legal_basis_note, t.data_subjects, t.data_categories,
  t.special_categories, t.large_scale, t.profiling, t.high_risk, t.recipients, t.transfers_extra_eu, t.transfer_details,
  t.retention, t.owner_id, m.display_name as owner, t.status, t.updated_at,
  d.id as dpia_id, d.status as dpia_status,
  (select count(*) from privacy_incident_treatments x where x.treatment_id = t.id) as incidents
from privacy_treatments t
left join members m on m.tenant_id = t.tenant_id and m.id = t.owner_id
left join privacy_dpias d on d.tenant_id = t.tenant_id and d.treatment_id = t.id
where (sqlc.narg(id)::uuid is null or t.id = sqlc.narg(id)::uuid) and (sqlc.arg(archived)::bool or t.status = 'active')
order by lower(t.name);

-- name: TreatmentApplications :many
-- Le applicazioni collegate ai trattamenti indicati.
select ta.treatment_id::text as treatment_id, e.id::text as id, coalesce(e.ref, '') as ref, e.title, coalesce(a.data_classification, '') as classification
from privacy_treatment_apps ta
join elements e on e.tenant_id = ta.tenant_id and e.id = ta.application_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
where ta.treatment_id = any(sqlc.arg(ids)::uuid[]) order by e.title;

-- name: MemberExists :one
select exists (select 1 from members where id = sqlc.arg(id));

-- name: CountElementsOfType :one
-- Gli elementi non cancellati e visibili del tipo indicato fra quelli elencati.
select count(*) from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.id = any(sqlc.arg(ids)::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and t.key = sqlc.arg(type_key);

-- name: ClearTreatmentApps :exec
delete from privacy_treatment_apps where treatment_id = sqlc.arg(treatment_id);

-- name: LinkTreatmentApps :exec
insert into privacy_treatment_apps (tenant_id, treatment_id, application_id)
select app_tenant(), sqlc.arg(treatment_id), a from unnest(sqlc.arg(applications)::uuid[]) a;

-- name: CreateTreatment :exec
insert into privacy_treatments (tenant_id, id, name, purpose, legal_basis, legal_basis_note, data_subjects, data_categories,
  special_categories, large_scale, profiling, high_risk, recipients, transfers_extra_eu, transfer_details, retention, owner_id, status, created_by)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name), sqlc.arg(purpose), sqlc.narg(legal_basis), sqlc.arg(legal_basis_note), sqlc.arg(data_subjects), sqlc.arg(data_categories),
  sqlc.arg(special_categories), sqlc.arg(large_scale), sqlc.arg(profiling), sqlc.arg(high_risk), sqlc.arg(recipients), sqlc.arg(transfers_extra_eu),
  sqlc.arg(transfer_details), sqlc.arg(retention), sqlc.narg(owner_id), sqlc.arg(status), sqlc.narg(created_by));

-- name: UpdateTreatment :exec
update privacy_treatments set name = sqlc.arg(name), purpose = sqlc.arg(purpose), legal_basis = sqlc.narg(legal_basis), legal_basis_note = sqlc.arg(legal_basis_note),
  data_subjects = sqlc.arg(data_subjects), data_categories = sqlc.arg(data_categories), special_categories = sqlc.arg(special_categories),
  large_scale = sqlc.arg(large_scale), profiling = sqlc.arg(profiling), high_risk = sqlc.arg(high_risk), recipients = sqlc.arg(recipients),
  transfers_extra_eu = sqlc.arg(transfers_extra_eu), transfer_details = sqlc.arg(transfer_details), retention = sqlc.arg(retention),
  owner_id = sqlc.narg(owner_id), status = sqlc.arg(status), updated_at = now() where id = sqlc.arg(id);

-- name: DeleteTreatment :one
delete from privacy_treatments where id = sqlc.arg(id) returning name;
