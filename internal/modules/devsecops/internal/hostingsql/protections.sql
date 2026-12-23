-- name: Protections :many
select p.id::text as id, p.name, p.kind, p.mode, coalesce(p.team_id::text, '')::text as team_id, coalesce(t.name, '')::text as team, p.note,
  p.verified_at, coalesce(m.display_name, '')::text as verified_by, p.verified_note, p.verify_days,
  protection_works(p.mode, p.archived_at, p.verified_at, p.verify_days) as works,
  coalesce((select array_agg(x.platform_id::text) from protection_targets x where x.tenant_id = p.tenant_id and x.protection_id = p.id and x.platform_id is not null), '{}')::text[] as platforms,
  coalesce((select array_agg(x.installation_id::text) from protection_targets x where x.tenant_id = p.tenant_id and x.protection_id = p.id and x.installation_id is not null), '{}')::text[] as installations,
  (select count(distinct ae.id) from protection_targets x join installations i on i.tenant_id = x.tenant_id and (i.id = x.installation_id or i.platform_id = x.platform_id) and i.retired_at is null
    join services s on s.tenant_id = i.tenant_id and s.id = i.service_id and s.archived_at is null
    join elements ae on ae.tenant_id = s.tenant_id and ae.id = s.application_element_id and ae.deleted_at is null and (ae.confidential_root_id is null or conf_viewer_ok(ae.confidential_root_id))
    where x.tenant_id = p.tenant_id and x.protection_id = p.id)::int as applications
from protections p
left join org_units t on t.tenant_id = p.tenant_id and t.id = p.team_id
left join members m on m.tenant_id = p.tenant_id and m.id = p.verified_by
where p.archived_at is null
order by lower(p.name);

-- name: ProtectionBlocks :many
select b.protection_id::text as protection_id, b.cve, b.note, coalesce(m.display_name, '')::text as declared_by, b.declared_at
from protection_blocks b left join members m on m.tenant_id = b.tenant_id and m.id = b.declared_by
order by b.declared_at desc, b.cve;

-- name: ProtectionInsert :one
insert into protections (name, kind, mode, team_id, note, verify_days)
values (sqlc.arg(name), sqlc.arg(kind), sqlc.arg(mode), sqlc.narg(team_id)::uuid, sqlc.arg(note), sqlc.arg(verify_days)) returning id::text;

-- name: ProtectionUpdate :execrows
update protections set name = sqlc.arg(name), kind = sqlc.arg(kind), mode = sqlc.arg(mode), team_id = sqlc.narg(team_id)::uuid, note = sqlc.arg(note),
  verify_days = sqlc.arg(verify_days), updated_at = now()
where id::text = sqlc.arg(id)::text and archived_at is null;

-- name: ProtectionArchive :execrows
update protections set archived_at = now(), updated_at = now() where id::text = sqlc.arg(id)::text and archived_at is null;

-- name: ProtectionVerify :execrows
update protections set verified_at = sqlc.arg(verified_at)::date, verified_by = sqlc.narg(member_id)::uuid, verified_note = sqlc.arg(note), updated_at = now()
where id::text = sqlc.arg(id)::text and archived_at is null;

-- name: ProtectionTargetsClear :exec
delete from protection_targets where protection_id = sqlc.arg(id)::uuid;

-- name: ProtectionTargetsAdd :exec
insert into protection_targets (protection_id, platform_id, installation_id)
select sqlc.arg(id)::uuid, p.id, null::uuid from platforms p where p.id::text = any(sqlc.arg(platforms)::text[]) and p.archived_at is null
union all select sqlc.arg(id)::uuid, null::uuid, i.id from installations i where i.id::text = any(sqlc.arg(installations)::text[]);

-- name: ProtectionKnown :one
select exists (select 1 from protections where id::text = sqlc.arg(id)::text and archived_at is null);

-- name: ProtectionBlock :exec
insert into protection_blocks (protection_id, cve, note, declared_by) values (sqlc.arg(id)::uuid, sqlc.arg(cve), sqlc.arg(note), sqlc.narg(member_id)::uuid)
on conflict (tenant_id, protection_id, cve) do update set note = excluded.note, declared_by = excluded.declared_by, declared_at = now();

-- name: ProtectionUnblock :execrows
delete from protection_blocks where protection_id::text = sqlc.arg(id)::text and cve = sqlc.arg(cve);

-- name: ProtectedServices :many
-- I servizi le cui scadenze dipendono da una protezione: quelli con un'installazione su Internet là dietro.
select distinct i.service_id::text as service_id from protection_targets t
join installations i on i.tenant_id = t.tenant_id and (i.id = t.installation_id or i.platform_id = t.platform_id) and i.exposure = 'internet' and i.retired_at is null
where t.protection_id::text = sqlc.arg(id)::text;
