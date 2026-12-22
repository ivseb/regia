-- name: ManagesAnyRequest :one
select exists (select 1 from role_assignments sh
  join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
  join elements e on e.tenant_id = sh.tenant_id and e.id = sh.element_id and e.deleted_at is null
  join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
  where r.key = any(sqlc.arg(role_keys)::text[]) and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid));

-- name: ChangeRequestID :one
select request_element_id from changes where id::text = $1;

-- name: FindChangeID :one
select id from changes where id::text = sqlc.arg(ref)::text or number = sqlc.arg(number)::text or sqlc.arg(number)::text = any(aliases)
order by (id::text = sqlc.arg(ref)::text) desc, (number = sqlc.arg(number)::text) desc limit 1;
