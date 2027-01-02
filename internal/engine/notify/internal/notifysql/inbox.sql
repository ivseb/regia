-- name: ListNotifications :many
select n.id, n.kind, n.payload, n.element_id, coalesce(e.ref, '') as element_key, coalesce(e.title, '') as title,
       coalesce(t.key, '') as type_key, coalesce(a.display_name, '') as actor_name, n.read_at, n.created_at
from notifications n
left join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id
left join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join members a on a.tenant_id = n.tenant_id and a.id = n.actor_id
where n.member_id = sqlc.arg(member_id)
  and (sqlc.narg(before_at)::timestamptz is null or (n.created_at, n.id) < (sqlc.narg(before_at), sqlc.narg(before_id)::uuid))
  and (not sqlc.arg(unread_only)::boolean or n.read_at is null)
  and (e.id is null or e.deleted_at is null)
  and conf_can_see(e.confidential_root_id, n.member_id)
  and ((case when n.kind='program' then program_delivery_allowed(n.member_id,n.payload) else true end)
 and (n.element_id is null or program_notice_allowed(n.element_id,n.member_id))
 and (n.element_id is not null or not (n.payload ? 'element_id') or exists (select 1 from elements pe
 where pe.tenant_id=n.tenant_id and pe.id::text=n.payload->>'element_id' and conf_can_see(pe.confidential_root_id,n.member_id)
 and program_notice_allowed(pe.id,n.member_id))))
order by n.created_at desc, n.id desc
limit sqlc.arg(row_limit);

-- name: CountUnread :one
-- Conta ciò che ListNotifications mostra: le stesse esclusioni, altrimenti il numero non si azzera mai.
select count(*) from (select 1 from notifications n
	left join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id
	where n.member_id = sqlc.arg(member_id) and n.read_at is null and (e.id is null or e.deleted_at is null) and conf_can_see(e.confidential_root_id, n.member_id)
	  and ((case when n.kind='program' then program_delivery_allowed(n.member_id,n.payload) else true end)
 and (n.element_id is null or program_notice_allowed(n.element_id,n.member_id))
 and (n.element_id is not null or not (n.payload ? 'element_id') or exists (select 1 from elements pe
 where pe.tenant_id=n.tenant_id and pe.id::text=n.payload->>'element_id' and conf_can_see(pe.confidential_root_id,n.member_id)
 and program_notice_allowed(pe.id,n.member_id)))) limit 100) x;

-- name: MarkRead :execrows
update notifications set read_at = coalesce(read_at, now()) where id::text = sqlc.arg(id)::text and member_id = sqlc.arg(member_id);

-- name: ResolveApproval :exec
update notifications set read_at = now()
where kind = 'approval' and read_at is null and payload->>'request_id' = sqlc.arg(request_id)::text
  and coalesce(payload->>'event', '') in ('', 'reminder', 'overdue', 'escalation')
  and (sqlc.arg(member_id)::text = '' or member_id::text = sqlc.arg(member_id)::text);

-- name: MarkAllRead :execrows
update notifications set read_at = now() where member_id = $1 and read_at is null;

-- name: GetPrefs :one
select muted_kinds, email_muted_kinds, push_on_kinds, push_off_kinds from notification_prefs where member_id = $1;

-- name: UpsertPrefs :exec
insert into notification_prefs (tenant_id, member_id, muted_kinds, email_muted_kinds, push_on_kinds, push_off_kinds)
values (app_tenant(), sqlc.arg(member_id), sqlc.arg(muted_kinds), sqlc.arg(email_muted_kinds), sqlc.arg(push_on_kinds), sqlc.arg(push_off_kinds))
on conflict (tenant_id, member_id) do update set muted_kinds = excluded.muted_kinds, email_muted_kinds = excluded.email_muted_kinds,
	push_on_kinds = excluded.push_on_kinds, push_off_kinds = excluded.push_off_kinds, updated_at = now();

-- name: SetWatch :exec
insert into watchers (tenant_id, element_id, member_id, muted) values (app_tenant(), sqlc.arg(element_id), sqlc.arg(member_id), sqlc.arg(muted))
on conflict (tenant_id, element_id, member_id) do update set muted = excluded.muted;

-- name: WatchStatus :one
with f as (
	select x.member_id from (
		select w.member_id from watchers w where w.element_id = sqlc.arg(element_id)::uuid and not w.muted
		union
		select e.reporter_id from elements e where e.id = sqlc.arg(element_id)::uuid and e.reporter_id is not null
		union
		select sh.member_id from role_assignments sh where sh.element_id = sqlc.arg(element_id)::uuid and sh.member_id is not null
			and assignment_active(sh.valid_from, sh.expires_at)
		union
		select gm.member_id from role_assignments sh, lateral group_effective_members(sh.group_id) gm(member_id)
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
		union
		select um.member_id from role_assignments sh
		join unit_members um on um.tenant_id = sh.tenant_id and um.unit_id = sh.holder_unit_id
			and (um.valid_to is null or um.valid_to >= current_date)
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
		union
		select u.manager_id from role_assignments sh
		join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id and u.manager_id is not null and not u.archived
		where sh.element_id = sqlc.arg(element_id)::uuid and assignment_active(sh.valid_from, sh.expires_at)
	) x
	where not exists (select 1 from watchers w where w.element_id = sqlc.arg(element_id)::uuid and w.member_id = x.member_id and w.muted)
)
select exists (select 1 from f where member_id = sqlc.arg(member_id)::uuid) as following,
       (exists (select 1 from elements e where e.id = sqlc.arg(element_id)::uuid and e.reporter_id = sqlc.arg(member_id)::uuid)
        or element_assigned(sqlc.arg(element_id)::uuid, sqlc.arg(member_id)::uuid))::boolean as auto,
       (select count(*) from f) as followers;

-- name: DeleteSilence :exec
delete from notification_silences where member_id = $1 and element_id = $2;

-- name: InsertSilence :exec
insert into notification_silences (tenant_id, member_id, element_id) values (app_tenant(), $1, $2)
on conflict do nothing;

-- name: ReadInformational :exec
update notifications set read_at = now()
where member_id = sqlc.arg(member_id) and element_id = sqlc.arg(element_id)::uuid and read_at is null and kind = any(sqlc.arg(kinds)::text[]);

-- name: ListSilenced :many
select element_id::text from notification_silences where member_id = $1;
