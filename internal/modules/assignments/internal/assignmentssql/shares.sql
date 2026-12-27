-- name: ShareTarget :one
select e.id::text as id, case when true then e.unit_id::text end as unit_id, (e.confidential_root_id is null or conf_can_see(e.confidential_root_id, sqlc.arg(member_id)::uuid))::boolean as visible
from elements e where (e.id::text = sqlc.arg(ref)::text or e.id = (select element_ref_id(sqlc.arg(ref)::text))) and e.deleted_at is null;

-- name: SharingHeader :one
select coalesce((select name from org_units where id = e.unit_id), '')::text as unit_name,
	array(select u.name from org_units u where u.id = any(e.shared_read)
	  and u.id not in (select unit_id from element_shares where element_id = e.id)
	  and u.id is distinct from q.id order by u.name)::text[] as inherited,
	(case when q.id = any(e.shared_read) and q.id is distinct from e.unit_id then coalesce(q.name, '') else '' end)::text as requesting
from elements e
left join ext_demand d on d.tenant_id = e.tenant_id and d.element_id = e.id
left join org_units q on q.tenant_id = d.tenant_id and q.id = d.requesting_unit_id
where e.id = sqlc.arg(id);

-- name: ListShares :many
select s.unit_id::text as unit_id, u.name as unit_name, s.level, coalesce(s.reason, '')::text as reason, coalesce(m.display_name, '')::text as by, s.created_at
from element_shares s join org_units u on u.id = s.unit_id left join members m on m.id = s.created_by
where s.element_id = sqlc.arg(element_id) order by u.name;

-- name: UpsertShare :exec
insert into element_shares (element_id, unit_id, level, reason, created_by)
values (sqlc.arg(element_id), sqlc.arg(unit_id)::uuid, sqlc.arg(level)::text, sqlc.arg(reason)::text, nullif(sqlc.arg(member_id)::text, '')::uuid)
on conflict (tenant_id, element_id, unit_id) do update set level = excluded.level, reason = excluded.reason,
  created_by = excluded.created_by, created_at = now();

-- name: ShareableUnit :one
select exists (select from org_units where id = sqlc.arg(unit_id)::uuid and not archived and kind <> 'supplier')::boolean as ok;

-- name: DeleteShare :execrows
delete from element_shares where element_id = sqlc.arg(element_id) and unit_id::text = sqlc.arg(unit_id)::text;

-- name: MoveElementUnit :exec
with recursive sub(id) as (
	  select sqlc.arg(element_id)::uuid union select e.id from elements e join sub on e.parent_id = sub.id
	), asset as ( -- l'asset logico mostra la stessa unità anche in Architettura
	  update ext_logical_asset set owner_unit_id = sqlc.arg(unit_id)::uuid where element_id = sqlc.arg(element_id)::uuid
	) update elements e set unit_id = sqlc.arg(unit_id)::uuid from sub
	where e.id = sub.id and (e.id = sqlc.arg(element_id)::uuid or e.unit_id is not distinct from sqlc.narg(previous_unit_id)::uuid);
