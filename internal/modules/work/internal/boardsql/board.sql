-- name: BoardViewSettings :one
select settings from views where system_key = sqlc.arg(system_key)::text;

-- name: StoreBoardView :exec
insert into views (tenant_id, id, name, kind, settings, space_id, shared, system_key)
values (app_tenant(), sqlc.arg(id), sqlc.arg(name)::text, 'board', sqlc.arg(settings)::jsonb, sqlc.arg(space_id)::uuid, true, sqlc.arg(system_key)::text)
on conflict (tenant_id, system_key) where system_key is not null do update set settings = excluded.settings, updated_at = now();

-- name: BoardPhaseCounts :many
select t.key as type_key, coalesce(o.name, '')::text as phase, count(*)::int as cards from elements e
join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.space_id = sqlc.arg(space_id) and t.key = any(sqlc.arg(types)::text[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
  and (e.resolved_at is null or e.resolved_at >= sqlc.arg(resolved_since))
group by 1, 2;

-- name: BoardMembers :many
select m.id, m.display_name from members m
where m.id::text = any(sqlc.arg(card_members)::text[]) or m.id in (select tm.member_id from unit_members tm join org_units t on t.tenant_id = tm.tenant_id and t.id = tm.unit_id and t.kind = 'team'
                                     where t.space_id = sqlc.arg(space_id)::uuid)
   or m.id in (select manager_id from org_units where kind = 'team' and space_id = sqlc.arg(space_id)::uuid)
order by m.display_name;

-- name: BoardEpics :many
select e.id, e.ref::text as key, e.title, coalesce(o.name, '')::text as state from elements e
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id in (
	select x.id from elements x where x.space_id = sqlc.arg(space_id) and x.type_id = (select id from element_types where key = 'epic')
	   and x.resolved_at is null and x.deleted_at is null and (x.confidential_root_id is null or conf_viewer_ok(x.confidential_root_id)) and not x.is_draft
	union select unnest(sqlc.arg(card_epics)::uuid[]))
order by e.rank collate "C" nulls last, e.number;

-- name: FieldOptions :many
select o.id, o.name, coalesce(o.color, '')::text as color from field_defs f
join options o on o.tenant_id = f.tenant_id and o.option_set_id = f.option_set_id and not o.archived
where f.key = sqlc.arg(field_key)::text order by o.ordinal;
