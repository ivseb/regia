-- name: ConfigServiceCounts :one
select (count(*) filter (where s.archived_at is null and s.application_element_id is null))::bigint as unmapped,
 (count(*) filter (where s.archived_at is not null))::bigint as archived
from services s left join elements e on e.tenant_id = s.tenant_id and e.id = s.application_element_id
where (e.id is null or e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: ConfigApplications :many
select e.id::text as id, e.ref::text as key, e.title as name, a.code from elements e
join ext_application a on a.tenant_id = e.tenant_id and a.element_id = e.id
join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) order by e.title limit 2000;

-- name: ConfigRequestFields :many
select f.key, f.name from field_defs f
join type_fields tf on tf.tenant_id = f.tenant_id and tf.field_id = f.id
join element_types t on t.tenant_id = tf.tenant_id and t.id = tf.type_id and t.key = 'business_request'
where not f.archived and f.data_type in ('text', 'string') group by f.key, f.name order by f.name;

-- name: ConfigServicesCount :one
select count(*) from services s left join elements e on e.tenant_id=s.tenant_id and e.id=s.application_element_id
 left join ext_application a on a.tenant_id=e.tenant_id and a.element_id=e.id
where (e.id is null or e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and (sqlc.arg(section)::text <> 'services' or s.archived_at is null)
  and (sqlc.arg(section)::text <> 'archived' or s.archived_at is not null)
  and (sqlc.narg(search)::text is null or strpos(lower(concat_ws(' ',s.name,s.repository,s.declared_application,e.ref,a.code,e.title)),lower(sqlc.narg(search)::text))>0);

-- name: ConfigServices :many
select s.id::text as id, s.name, s.repository, s.provider, s.declared_application as declared, s.application_element_id as application_id,
  e.ref as application_key, e.title as application, s.mapping_source as mapping, s.first_seen_at as first_seen, s.last_seen_at as last_seen,
  s.archived_at, s.archived_note
from services s left join elements e on e.tenant_id=s.tenant_id and e.id=s.application_element_id
 left join ext_application a on a.tenant_id=e.tenant_id and a.element_id=e.id
where (e.id is null or e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
  and (sqlc.arg(section)::text <> 'services' or s.archived_at is null)
  and (sqlc.arg(section)::text <> 'archived' or s.archived_at is not null)
  and (sqlc.narg(search)::text is null or strpos(lower(concat_ws(' ',s.name,s.repository,s.declared_application,e.ref,a.code,e.title)),lower(sqlc.narg(search)::text))>0)
order by (s.archived_at is not null),(s.application_element_id is not null),s.name,s.id
limit sqlc.arg(row_limit)::bigint offset sqlc.arg(row_offset)::bigint;

-- name: EnvironmentKind :one
select kind from environments where id::text = $1;

-- name: EnvironmentAliasClash :one
select coalesce(string_agg(x, ', '), '')::text from unnest(sqlc.arg(aliases)::text[]) x
where exists (select 1 from environments e where e.id::text <> sqlc.arg(id)::text and (lower(e.name) = x or x = any(e.aliases)));

-- name: UpdateEnvironment :execrows
update environments set is_production = coalesce(sqlc.narg(production)::boolean, is_production), ordinal = coalesce(sqlc.narg(ordinal)::int, ordinal),
  kind = coalesce(sqlc.narg(kind)::text, kind), ignored = coalesce(sqlc.narg(ignored)::boolean, ignored), aliases = coalesce(sqlc.narg(aliases)::text[], aliases)
where id::text = sqlc.arg(id)::text;

-- name: EnvironmentServiceIDs :many
select distinct service_id::text from deployments where environment_id::text = $1 and service_id is not null;

-- name: LockServiceForConfig :one
select application_element_id, archived_at from services where id::text = $1 for update;

-- name: ActiveInternalMember :one
select exists(select 1 from members where id::text=$1 and status='active'
       and member_type='standard' and (access_until is null or access_until>now()));

-- name: SetServiceIntakeOwner :exec
update services set intake_owner_id=sqlc.narg(owner) where id::text=sqlc.arg(id)::text;

-- name: ArchiveService :exec
update services set archived_at = now(), archived_note = $2, archived_by_inventory = false where id::text = $1;

-- name: RestoreService :exec
update services set archived_at = null, archived_note = null, archived_by_inventory = false where id::text = $1;

-- name: MapServiceApplication :exec
update services set application_element_id = sqlc.narg(application_id), mapping_source = sqlc.narg(source) where id::text = sqlc.arg(id)::text;

-- name: LockChange :one
select number, aliases from changes where id::text = $1 for update;

-- name: ChangeNumberTaken :one
select exists (select 1 from changes where id::text <> $1 and (number = $2 or $2 = any(aliases)));

-- name: RenumberChange :exec
update changes set number = $2, aliases = $3, updated_at = now() where id::text = $1;

-- name: RetitleChange :exec
update changes set title = $2, updated_at = now() where id::text = $1;

-- name: LinkChangeRequest :exec
update changes set request_element_id = sqlc.narg(request_id), request_source = sqlc.narg(source), updated_at = now() where id::text = sqlc.arg(id)::text;

-- Un change non si mostra a chi non vede nessuna delle applicazioni dei suoi rilasci o installazioni, se almeno una è riservata.
-- name: HiddenChanges :many
with links as (
  select r.change_id, s.application_element_id as app from releases r join services s on s.tenant_id = r.tenant_id and s.id = r.service_id
  where r.change_id = any(sqlc.arg(ids)::uuid[]) and s.application_element_id is not null
  union
  select d.change_id, d.application_element_id from deployments d where d.change_id = any(sqlc.arg(ids)::uuid[]) and d.application_element_id is not null
), seen as (
  select l.change_id, (ap.confidential_root_id is not null and not conf_viewer_ok(ap.confidential_root_id)) as hidden
  from links l join elements ap on ap.id = l.app
)
select change_id::text from seen group by change_id having bool_or(hidden) and not bool_or(not hidden);
