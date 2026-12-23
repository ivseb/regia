-- name: StateOptionLabels :many
select o.name, o.labels from options o join option_sets s on s.tenant_id = o.tenant_id and s.id = o.option_set_id
where s.kind = 'state' and o.labels <> '{}'::jsonb order by o.archived, o.ordinal, o.created_at;

-- name: ElementTagRows :many
select et.element_id, t.id as tag_id, t.name, coalesce(t.color, '') as color
from element_tags et
join tags t on t.tenant_id = et.tenant_id and t.id = et.tag_id
where et.element_id = any(@ids::uuid[]) and (t.owner_id is null or t.owner_id::text = @member_id::text)
order by lower(t.name), t.id;

-- name: ReservedRoleLabel :one
select coalesce(string_agg(x.label, '; ' order by x.ord), '')::text as label from (
    select k.ord, coalesce(r.name, k.key) || coalesce(' · ' || (
        select string_agg(coalesce(m.display_name, 'gruppo ' || g.name, u.name), ', ' order by coalesce(m.display_name, g.name, u.name))
        from role_assignments sh
        left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
        left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
        left join org_units u on u.tenant_id = sh.tenant_id and u.id = sh.holder_unit_id
        where sh.element_id = @element_id::uuid and sh.role_id = r.id and assignment_active(sh.valid_from, sh.expires_at)), '') as label
    from unnest(@roles::text[]) with ordinality k(key, ord)
    left join roles r on r.key = k.key
) x;

-- name: TypeHiddenAmong :many
-- Le voci dell'elenco di un tipo nascosto in cui la persona non è coinvolta. Il «case» tiene l'ordine: senza, il
-- database cerca il coinvolgimento, che costa, anche per le voci di tutti gli altri tipi.
select e.id::text from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where e.id = any(@ids::uuid[])
  and case when t.key = any(@hidden::text[]) then not coalesce(element_involved(e.id, sqlc.narg(member_id)::uuid), true) else false end;

-- name: ElementTypeIDsByKeys :many
select id from element_types where key = any(@keys::text[]);

-- name: ElementTypeKeyExists :one
select exists (select 1 from element_types where key = @key::text);

-- name: ElementTypeKeysByName :many
select key from element_types order by name;

-- name: GroupNamesOrdered :many
select name from groups order by lower(name);

-- name: GroupNameMatching :one
select name from groups where lower(name) = lower(@name::text);
