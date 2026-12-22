-- name: Claim :one
select project_id::text, work_package_id::text, number from ext_progress_claim where element_id = $1;

-- name: RevokeClaim :execrows
update ext_progress_claim set status = 'rejected', revoked_by = $2, revoked_at = now(), revoke_note = $3
    where element_id = $1 and status = 'accepted';

-- name: RecordProgress :exec
insert into ext_plan_progress (tenant_id, element_id, percent, note, member_id)
    values (app_tenant(), $1, $2, $3, $4);

-- name: RevokeDeliverable :execrows
update ext_deliverable set status = 'rejected', revoked_by = $2, revoked_at = now(), revoke_note = $3
    where element_id = $1 and status = 'accepted';

-- name: SupplierContacts :many
select sh.member_id::text from role_assignments sh
    join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = @role_key::text
    where sh.element_id = @element_id and sh.member_id is not null;
