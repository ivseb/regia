-- name: CatalogCodeElementID :one
select element_id::text as id from (
    select a.element_id, a.code from ext_application a union all select c.element_id, c.code from ext_capability c) x
    where lower(x.code) = lower(@code::text) limit 1;

-- name: ParticipantAmong :many
select e.id::text from elements e where e.id = any(@ids::uuid[])
    and (e.reporter_id = @member_id::uuid or e.assignee_id = @member_id::uuid
      or e.id = any(coalesce((select signer_elements(@member_id::uuid)), '{}')::uuid[]) or element_assigned(e.id, @member_id::uuid));

-- name: IsElementTypeArchived :one
select (archived_at is not null)::boolean as archived from element_types where id = @type_id::uuid;

-- name: NextSpaceNumber :one
update spaces set next_number = next_number + 1
    where key = @space_key::text and not archived
      and exists (select 1 from space_types st where st.space_id = spaces.id and st.type_id = @type_id::uuid)
    returning id, (sqlc.arg(base)::bigint + next_number - 1)::bigint as assigned_number;

-- name: NextSpaceAuxNumber :one
update spaces set next_aux_number = next_aux_number + 1
    where key = @space_key::text and not archived
      and exists (select 1 from space_types st where st.space_id = spaces.id and st.type_id = @type_id::uuid)
    returning id, (sqlc.arg(base)::bigint + next_aux_number - 1)::bigint as assigned_number;

-- name: InsertElement :exec
insert into elements (tenant_id, id, space_id, type_id, number, title, body_text, state_id,
                      assignee_id, reporter_id, parent_id, unit_id, fields, created_by, updated_by)
    values (app_tenant(), @id::uuid, @space_id::uuid, @type_id::uuid, @number::bigint, @title::text, @body_text::text, sqlc.narg(state_id)::uuid,
            sqlc.narg(assignee_id)::uuid, sqlc.narg(member_id)::uuid, sqlc.narg(parent_id)::uuid, sqlc.narg(unit_id)::uuid, @fields::jsonb, sqlc.narg(member_id)::uuid, sqlc.narg(member_id)::uuid);

-- name: IsOwnerUnit :one
select exists (select from org_units where id = @unit_id::uuid and kind <> 'supplier' and not archived);

-- name: CountPendingApprovals :one
select count(*) from approval_requests where element_id = @element_id::uuid and status = 'pending';

-- name: UpdateElementContent :exec
update elements set title = @title::text, body_text = @body_text::text, fields = @fields::jsonb, version = version + 1, updated_by = sqlc.narg(member_id)::uuid
    where id = @id::uuid;

-- name: ElementUnitAccess :one
select unit_id, shared_write::text[] as shared_write from elements where id = @element_id::uuid;
