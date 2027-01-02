-- name: InsertActivity :exec
insert into activities (tenant_id, element_id, actor_id, kind, field_key, added, removed)
    values (app_tenant(), @element_id::uuid, sqlc.narg(actor_id)::uuid, @kind::text, sqlc.narg(field_key)::text, sqlc.narg(added)::jsonb, sqlc.narg(removed)::jsonb);

-- name: ListActivities :many
-- Senza after prende le voci più recenti (con before, le più recenti prima di quella); con after le prime che la
-- seguono. Chi le riceve le rimette dalla più vecchia.
select a.id, a.actor_id, coalesce(m.display_name, '')::text as actor_name, a.kind, a.field_key, a.added, a.removed, a.created_at
from activities a left join members m on m.tenant_id = a.tenant_id and m.id = a.actor_id
where a.element_id = @element_id::uuid and a.id > @after::bigint and (@before::bigint = 0 or a.id < @before::bigint)
  and (sqlc.narg(hours_of)::text[] is null or a.kind <> 'work' or a.field_key is distinct from 'time' or a.actor_id::text = any(sqlc.narg(hours_of)::text[]))
order by case when @after::bigint > 0 then a.id end, a.id desc limit @max_rows::int;

-- name: ListRelationTypeNames :many
select key, outward_name, inward_name, is_system from relation_types;

-- name: ElementRefID :one
select case when true then element_ref_id(@ref::text) end as id;

-- name: ElementRefLabel :one
select (coalesce(e.ref, '') || ' ' || e.title)::text as label from elements e
    join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id where e.id = @element_id::uuid;

-- name: MaxActivityID :one
select coalesce(max(id), 0)::bigint as last_id from activities where element_id = @element_id::uuid;

-- name: ProcessNamesOfVersions :one
select a.name as from_name, b.name as to_name from process_versions va
    join process_definitions a on a.tenant_id = va.tenant_id and a.id = va.process_id,
    process_versions vb join process_definitions b on b.tenant_id = vb.tenant_id and b.id = vb.process_id
    where va.id = @from_version::uuid and vb.id = @to_version::uuid;

-- name: ListChangeEffectActivities :many
select a.field_key::text as what, coalesce(a.added->>'type', d.title, a.added->>'document', '')::text as name
    from activities a left join elements d on d.tenant_id = a.tenant_id and a.kind = 'docplan' and d.id::text = a.added->>'deliverable'
    where a.element_id = @element_id::uuid and a.id > @after::bigint
      and ((a.kind = 'review' and a.field_key = 'not_needed') or (a.kind = 'docplan' and a.field_key in ('not_required', 'phase_skipped')))
    order by a.id;

-- name: SetElementProcessVersion :exec
update elements set process_version_id = sqlc.narg(version_id)::uuid where id = @element_id::uuid;

-- name: ProcessVersionNumber :one
select number from process_versions where id = @version_id::uuid;
