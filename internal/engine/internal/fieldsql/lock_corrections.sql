-- name: TypeLockCorrections :many
select data_key, roles from type_lock_corrections where type_id = @type_id::uuid;

-- name: UpsertTypeLockCorrection :exec
insert into type_lock_corrections (tenant_id, type_id, data_key, roles, updated_by)
values (app_tenant(), @type_id::uuid, @data_key::text, @roles::text[], sqlc.narg(updated_by)::uuid)
on conflict (tenant_id, type_id, data_key) do update set roles = excluded.roles, updated_at = now(), updated_by = excluded.updated_by;

-- name: DeleteTypeLockCorrection :exec
delete from type_lock_corrections where type_id = @type_id::uuid and data_key = @data_key::text;

-- name: ElementRoleNames :many
select coalesce(key, '')::text as key, name from roles where key = any(@keys::text[]) and 'object' = any(scopes) order by name;

-- name: CorrectionAudience :many
-- Chi ha approvato l'elemento e chi ha sull'organizzazione uno dei permessi indicati, da solo o con un gruppo.
select m.id::text as id, m.display_name from members m
where m.status = 'active' and (
    exists (select 1 from approval_steps s join approval_requests r on r.tenant_id = s.tenant_id and r.id = s.request_id
            where r.element_id = @element_id::uuid and s.decided_by = m.id and s.decision in ('approved', 'approved_with_conditions')
              and r.status in ('approved', 'approved_with_conditions'))
    or exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
               where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null
                 and ra.config_kind is null and ro.permissions && @permissions::text[]
                 and assignment_active(ra.valid_from, ra.expires_at)
                 and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)))
order by m.display_name;
