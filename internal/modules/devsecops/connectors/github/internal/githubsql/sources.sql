-- name: ReaderCandidates :many
select kind::text as kind, id::text as id, name::text as name from (
  select 'member' kind, id, display_name as name from members
  where member_type = 'standard' and status = 'active' and (access_until is null or access_until > now())
  union all select 'group', id, name from groups where system_kind is distinct from 'all_members'
) d
where strpos(lower(name), lower(sqlc.arg(search)::text)) > 0 order by lower(name), id limit 21;

-- name: SourceReaders :many
select a.source, (case when r.member_id is null then 'group' else 'member' end)::text as kind,
  coalesce(r.member_id, r.group_id)::text as id, coalesce(m.display_name, g.name)::text as name
from application_sources a join application_source_readers r using (tenant_id, source)
left join members m on (m.tenant_id, m.id) = (r.tenant_id, r.member_id)
left join groups g on (g.tenant_id, g.id) = (r.tenant_id, r.group_id)
where a.application_id = $1 order by 4, 3;

-- name: DeleteSourceReaders :exec
delete from application_source_readers where source = $1;

-- name: InsertSourceReaders :execrows
insert into application_source_readers (source, member_id, group_id)
select sqlc.arg(source)::text, case when kind = 'member' then id end, case when kind = 'group' then id end
from (
  select 'member' kind, id, display_name as name from members
  where member_type = 'standard' and status = 'active' and (access_until is null or access_until > now())
  union all select 'group', id, name from groups where system_kind is distinct from 'all_members'
) d where (kind = 'member' and id = any(sqlc.arg(members)::uuid[])) or (kind = 'group' and id = any(sqlc.arg(groups)::uuid[]));

-- name: AllowedSources :many
with available as (
  select r.*, count(*) over (partition by lower(r.full_name)) as copies
  from connector_repositories r join integrations i on (i.tenant_id, i.id) = (r.tenant_id, r.integration_id)
  where i.active and i.kind = 'github' and not r.archived and r.missing_since is null
), legacy as (
  select distinct x as name from discovery_config c, unnest(c.repositories) as x
  where sqlc.arg(admin)::boolean and not exists (select from application_sources a where lower(a.source) = lower(x))
)
select a.source::text as name, coalesce(a.repository_id::text, '')::text as repository, a.application_id::text as application,
  coalesce(nullif(a.branch, ''), r.default_branch, '')::text as branch, a.revision::text as revision, e.ref::text as ref,
  coalesce(r.repository_role, '')::text as role
from application_sources a join elements e on (e.tenant_id, e.id) = (a.tenant_id, a.application_id)
join ext_application x on (x.tenant_id, x.element_id) = (a.tenant_id, a.application_id)
left join available r on (r.tenant_id, r.id, r.application_element_id) = (a.tenant_id, a.repository_id, a.application_id)
where sqlc.arg(catalog)::boolean and a.enabled and (sqlc.arg(admin)::boolean or exists (
  select from application_source_readers sr where sr.source = a.source
  and (sr.member_id = sqlc.arg(member_id)::uuid or sr.group_id in (select member_groups(sqlc.arg(member_id)::uuid)))))
  and e.deleted_at is null and x.joined_into is null
  and (a.repository_id is null or (r.copies = 1 and r.mapping_status = 'confirmed' and r.full_name = a.source))
union all
select l.name::text, coalesce(r.id::text, '')::text, ''::text, coalesce(r.default_branch, '')::text, ''::text, ''::text, coalesce(r.repository_role, '')::text
from legacy l left join available r on lower(l.name) = lower(r.full_name)
where starts_with(l.name, 'https://github.com/') or r.copies = 1 order by 1;

-- name: SourceIntegration :one
select r.integration_id::text as integration_id from connector_repositories r
join integrations i on (i.tenant_id, i.id) = (r.tenant_id, r.integration_id)
where i.active and i.kind = 'github' and r.id = sqlc.arg(repository_id)::uuid and lower(r.full_name) = lower(sqlc.arg(full_name)::text)
  and r.missing_since is null and not r.archived;
