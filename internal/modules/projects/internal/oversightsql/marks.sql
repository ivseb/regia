-- name: ByAdmin :many
-- Gli interventi d'ufficio sul progetto e sulle sue voci, dal più recente.
select r.id, sc.project_id::text as project_id, r.action, r.reason, r.created_at, coalesce(m.display_name, '')::text as who, e.title
from project_scope(@project_ids::uuid[]) sc
join admin_reviews r on r.element_id = sc.element_id
join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
left join members m on m.tenant_id = r.tenant_id and m.id = r.actor
order by r.created_at desc, r.id;

-- name: Reads :many
select r.kind, r.item_id, r.read_at::pg_catalog.timestamptz as read_at, coalesce(m.display_name, '')::text as who
from project_oversight_reads r
left join members m on m.tenant_id = r.tenant_id and m.id = r.read_by;

-- name: MarkRead :execrows
insert into project_oversight_reads (tenant_id, kind, item_id, read_by)
values (app_tenant(), @kind, @item_id, sqlc.narg(member_id)::uuid) on conflict (tenant_id, kind, item_id) do nothing;

-- name: LatestPoint :one
select taken_at::pg_catalog.timestamptz as taken_at, states from project_oversight_points order by taken_at desc limit 1;

-- name: InsertPoint :exec
insert into project_oversight_points (tenant_id, taken_by, states) values (app_tenant(), sqlc.narg(member_id)::uuid, @states::jsonb);

-- name: PrunePoints :exec
-- Il confronto usa solo l'ultima fotografia; le precedenti servono a rimediare a una presa per sbaglio.
delete from project_oversight_points where id not in (select p.id from project_oversight_points p order by p.taken_at desc limit 12);

-- name: RecentReminders :many
-- Le cose già sollecitate da poco, per elemento (una valutazione, o il progetto per chi deve farlo avanzare).
select distinct a.element_id from activities a
where a.element_id = any(@element_ids::uuid[]) and a.kind = 'sla' and a.field_key = 'chased' and a.created_at > @since::pg_catalog.timestamptz;

-- name: TeamMembers :many
-- Le persone del team a cui è assegnata una valutazione, con chi lo guida.
select um.member_id::uuid as member_id from ext_review x
join unit_members um on um.tenant_id = x.tenant_id and um.unit_id = x.unit_id and (um.valid_to is null or um.valid_to >= current_date)
where x.element_id = @review_id::uuid
union
select u.manager_id::uuid from ext_review x join org_units u on u.tenant_id = x.tenant_id and u.id = x.unit_id
where x.element_id = @review_id::uuid and u.manager_id is not null;

-- name: RoleHolders :many
select ra.member_id, ra.group_id from role_assignments ra
join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id and r.key = any(@roles::text[])
where ra.element_id = @element_id::uuid and assignment_active(ra.valid_from, ra.expires_at) and (ra.member_id is not null or ra.group_id is not null);
