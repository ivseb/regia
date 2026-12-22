-- name: ListPeople :many
select id::text as id, holder_id::text as holder_id, kind::text as kind, name::text as name, access::text as access, reason::text as reason, until from (
 select m.id::text id,m.id::text holder_id,'member' kind,m.display_name name,'owner' access,'' reason,null::timestamptz until
  from discoveries d join members m on m.id=d.owner_id where d.id=sqlc.arg(id)::uuid
 union all
 select ra.id::text,coalesce(ra.member_id,ra.group_id,ra.holder_unit_id)::text,case when ra.member_id is not null then 'member' when ra.group_id is not null then 'group' else 'unit' end,
  coalesce(m.display_name,g.name,u.name,''),
  case r.key when 'discovery_publisher' then 'publish' when 'discovery_editor' then 'edit' else 'read' end,
  coalesce(ra.reason,''),ra.expires_at - interval '1 day'
  from role_assignments ra join roles r on r.id=ra.role_id and 'discovery'=any(r.scopes)
  left join members m on m.id=ra.member_id left join groups g on g.id=ra.group_id left join org_units u on u.id=ra.holder_unit_id
  where ra.discovery_id=sqlc.arg(id)::uuid and ra.revoked_at is null and (ra.expires_at is null or ra.expires_at>now())) a
 order by access='owner' desc,name;

-- name: AssignRole :one
insert into role_assignments (tenant_id, role_id, discovery_id, member_id, group_id, holder_unit_id,
    valid_from, expires_at, origin, reason, granted_by)
    select app_tenant(), r.id, sqlc.arg(discovery_id)::uuid, sqlc.narg(member)::uuid, sqlc.narg(grp)::uuid, sqlc.narg(unit)::uuid, now(), (sqlc.narg(until)::text::date + 1)::timestamptz, 'manual', sqlc.arg(reason), sqlc.narg(granted_by)::uuid
    from roles r where r.key = sqlc.arg(role_key) and 'discovery' = any(r.scopes)
    returning id::text as id, role_id::text as role_id;

-- name: ActiveStandardMember :one
select exists(select from members where id=sqlc.arg(id)::uuid and status='active' and member_type='standard');

-- name: IsOwner :one
select exists(select from discoveries where id=sqlc.arg(discovery_id)::uuid and owner_id=sqlc.arg(member)::uuid);

-- name: GroupExists :one
select exists(select from groups where id=sqlc.arg(id)::uuid);

-- name: UnitExists :one
select exists(select from org_units where id=sqlc.arg(id)::uuid and not archived and kind <> 'supplier');

-- name: CloseHeld :execrows
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
    revoked_by = nullif(sqlc.arg(revoked_by)::text, '')::uuid, revoke_reason = sqlc.arg(reason)
    where discovery_id = sqlc.arg(discovery_id)::uuid and revoked_at is null and (expires_at is null or expires_at > now())
    and member_id is not distinct from sqlc.narg(member)::uuid and group_id is not distinct from sqlc.narg(grp)::uuid and holder_unit_id is not distinct from sqlc.narg(unit)::uuid;

-- name: RevokeAssignment :one
update role_assignments set expires_at = greatest(now(), valid_from), revoked_at = now(),
    revoked_by = nullif(sqlc.arg(revoked_by)::text, '')::uuid, revoke_reason = sqlc.arg(reason)
    where id = sqlc.arg(id)::uuid and discovery_id = sqlc.arg(discovery_id)::uuid and revoked_at is null and (expires_at is null or expires_at > now())
    returning member_id, group_id, holder_unit_id, role_id::text as role_id;

-- name: DeleteMemberSummaries :exec
delete from discovery_summaries where discovery_id=sqlc.arg(discovery_id)::uuid and member_id=sqlc.arg(member)::uuid;

-- name: DeleteSummaries :exec
delete from discovery_summaries where discovery_id=sqlc.arg(discovery_id)::uuid;
