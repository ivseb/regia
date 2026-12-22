-- name: ListRates :many
select r.id::text as id, r.member_id, m.display_name as member, r.role_key, r.hourly_cents, r.currency, r.valid_from, r.valid_to, r.note,
	(select count(*) from cost_entries c where c.rate_id = r.id) as uses
from rates r left join members m on m.tenant_id = r.tenant_id and m.id = r.member_id
where r.provider_element_id is null
order by r.member_id is not null, coalesce(r.role_key, m.display_name), r.valid_from desc;

-- name: MemberExists :one
select exists (select 1 from members where id::text = $1)::boolean as ok;

-- name: RateOverlaps :one
select exists (select 1 from rates where id::text <> sqlc.arg(id)::text
	and member_id is not distinct from sqlc.narg(member_id)::uuid and role_key is not distinct from sqlc.narg(role_key)::text and provider_element_id is null
	and valid_from <= coalesce(sqlc.narg(valid_to)::date, 'infinity') and coalesce(valid_to, 'infinity') >= sqlc.arg(valid_from)::date)::boolean as overlaps;

-- name: AddRate :exec
insert into rates (tenant_id, id, member_id, role_key, hourly_cents, currency, valid_from, valid_to, note, created_by)
values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: UpdateRate :one
update rates r set member_id = $2, role_key = $3, hourly_cents = $4, currency = $5, valid_from = $6, valid_to = $7, note = $8
from rates old where r.id = $1 and old.tenant_id = r.tenant_id and old.id = r.id returning old.member_id, old.role_key;

-- name: RateHolder :one
select member_id, role_key from rates where id::text = $1;

-- name: DeleteRateCosts :exec
delete from cost_entries where rate_id = $1 and source = 'work_log';

-- name: DeleteRate :exec
delete from rates where id = $1;

