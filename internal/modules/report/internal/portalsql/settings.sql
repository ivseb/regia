-- name: PortalSettings :one
select welcome, types, phase_texts, updated_at from portal_settings;

-- name: ExposedTypes :many
select key, name from element_types where portal_enabled order by name;

-- name: AvailableTypes :many
select t.key, t.name from element_types t
where t.module in ('strategy', 'core', 'grc') and exists (select 1 from space_types st where st.type_id = t.id)
order by t.name;

-- name: ProcessDefinition :one
select definition from process_versions where id = $1;

-- name: SyncPortalTypes :exec
update element_types set portal_enabled = (key = any(sqlc.arg(keys)::text[])), updated_at = now()
where portal_enabled <> (key = any(sqlc.arg(keys)::text[]));

-- name: SaveSettings :exec
insert into portal_settings (tenant_id, welcome, types, phase_texts, updated_by, updated_at)
values (app_tenant(), sqlc.arg(welcome), sqlc.arg(types), sqlc.arg(phase_texts), sqlc.narg(updated_by), now())
on conflict (tenant_id) do update set welcome = excluded.welcome, types = excluded.types, phase_texts = excluded.phase_texts,
  updated_by = excluded.updated_by, updated_at = now();

-- name: RemapPhaseTexts :exec
update portal_settings s set phase_texts = (select jsonb_object_agg(coalesce(@phases::jsonb ->> lower(t.key), t.key), t.value) from jsonb_each(s.phase_texts) t)
where exists (select 1 from jsonb_object_keys(s.phase_texts) k where @phases::jsonb ? lower(k));
