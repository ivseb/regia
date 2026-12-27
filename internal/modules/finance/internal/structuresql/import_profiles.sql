-- name: Profiles :many
select id, name, target, mapping, updated_at from import_profiles where target = $1 order by lower(name);

-- name: GetProfile :one
select id, name, target, mapping, updated_at from import_profiles where id::text = $1 and target in ('cost_entries', 'work_logs');

-- name: InsertProfile :exec
insert into import_profiles (tenant_id, id, name, target, mapping, created_by) values (app_tenant(), $1, $2, $3, $4, sqlc.narg(created_by));

-- name: UpdateProfile :execrows
update import_profiles set name = $2, mapping = $3, updated_at = now() where id::text = $1;

-- name: DeleteProfile :execrows
delete from import_profiles where id::text = $1;

-- name: ActiveCategories :many
select id, name, code from cost_categories where active;

-- name: OrgUnitNames :many
select id, name from org_units;

-- name: ImportedCostRefs :many
select source_ref from cost_entries where source = 'import' and source_ref = any($1::text[]);

-- name: ImportedHourRefs :many
select source_ref from work_logs where source_ref = any($1::text[]);

-- name: MembersByEmail :many
select id::text as id, display_name, lower(email)::text as email from members where email is not null and status <> 'anonymized';

-- name: TeamRoleOf :one
select m.job_profile from unit_members um join org_units t on t.tenant_id = um.tenant_id and t.id = um.unit_id
join members m on m.tenant_id = um.tenant_id and m.id = um.member_id
where t.kind = 'team' and t.space_id = $1 and um.member_id = $2 limit 1;

-- Gli ordini con quel numero; quelli arrivati da un file hanno il prefisso con cui l'importazione riconosce le righe.
-- name: OrdersByRef :many
select o.id, o.element_id, o.cost_category_id, c.name as category, o.org_unit_id, o.supplier, o.capitalizable, o.order_closed
from cost_entries o join cost_categories c on c.tenant_id = o.tenant_id and c.id = o.cost_category_id
where o.kind = 'committed' and (o.source_ref = sqlc.arg(ref)::text or o.source_ref = 'ref:' || sqlc.arg(ref)::text)
order by o.order_closed, o.entry_date, o.id;
