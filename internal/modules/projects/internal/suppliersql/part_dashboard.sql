-- name: PartMonths :many
select to_char(r.period, 'YYYY-MM-DD') as period,
		  coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint as actual_cents,
		  coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint as committed_cents
		from cost_rollups r where r.element_id in (select f.id from finance_family(sqlc.arg(element_id)::uuid) f
union select f.id from ext_work_package w, finance_family(w.impact_id) f where w.element_id = sqlc.arg(element_id)::uuid and w.impact_id is not null) group by r.period order by r.period;

-- name: PartPeople :many
select m.display_name, sum(l.minutes)::bigint as minutes
		from work_logs l join members m on m.tenant_id = l.tenant_id and m.id = l.member_id
		where l.element_id in (select f.id from finance_family(sqlc.arg(element_id)::uuid) f
union select f.id from ext_work_package w, finance_family(w.impact_id) f where w.element_id = sqlc.arg(element_id)::uuid and w.impact_id is not null) group by m.display_name order by 2 desc, 1;

-- name: LinkedRisks :many
select distinct on (k.id) k.id::text, k.ref::text as ref, k.title, coalesce(o.name, ''), v.ref::text as via,
  (v.id = (sqlc.arg(ids)::uuid[])[1] and coalesce(rel.created_by = sqlc.narg(actor)::uuid, false))::boolean as own_link
from relations rel
join elements k on k.tenant_id = rel.tenant_id and k.deleted_at is null and (k.confidential_root_id is null or conf_viewer_ok(k.confidential_root_id))
  and k.id = case when rel.source_id = any(sqlc.arg(ids)::uuid[]) then rel.target_id else rel.source_id end
join elements v on v.tenant_id = rel.tenant_id and v.id = case when rel.source_id = any(sqlc.arg(ids)::uuid[]) then rel.source_id else rel.target_id end
join element_types t on t.tenant_id = k.tenant_id and t.id = k.type_id and t.key = 'risk'
left join options o on o.tenant_id = k.tenant_id and o.id = k.state_id
where (rel.source_id = any(sqlc.arg(ids)::uuid[]) or rel.target_id = any(sqlc.arg(ids)::uuid[]))
  and coalesce(o.category, '') not in ('done', 'cancelled')
order by k.id, (v.id = (sqlc.arg(ids)::uuid[])[1]) desc limit 20;

-- name: MyParts :many
select w.element_id::text, w.project_id::text, coalesce(po.name, '')
from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
join elements p on p.tenant_id = w.tenant_id and p.id = w.project_id and p.deleted_at is null
left join options po on po.tenant_id = p.tenant_id and po.id = p.state_id
where coalesce(o.category, '') not in ('done', 'cancelled') and coalesce(po.category, '') not in ('done', 'cancelled')
  and exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
    where sh.element_id = w.element_id and r.key = any(sqlc.arg(roles))
      and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid))
order by p.number, e.number limit 200;

-- name: FollowsPart :one
select exists (select 1 from ext_work_package w
join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
join role_assignments sh on sh.tenant_id = w.tenant_id and sh.element_id = w.element_id
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = any(sqlc.arg(roles))
where w.project_id = sqlc.arg(project_id)::uuid and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, sqlc.arg(member_id)::uuid));
