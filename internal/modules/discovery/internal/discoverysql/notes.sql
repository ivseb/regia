-- name: SourceVersions :many
select s.id::text as id, s.version, m.display_name as name, s.title, s.kind, s.private, s.added as at, (s.author_id=app_member())::boolean as mine, s.body
from discovery_sources s join members m on m.id=s.author_id where s.discovery_id=sqlc.arg(discovery_id)::uuid and s.id=sqlc.arg(id)::uuid order by s.version desc limit 10;

-- name: LatestSources :many
select distinct on(s.id) s.id::text as id, s.version, m.display_name as name, s.title, s.kind, s.private, s.added as at, (s.author_id=app_member())::boolean as mine, left(s.body,320)::text as body
from discovery_sources s join members m on m.id=s.author_id where s.discovery_id=sqlc.arg(discovery_id)::uuid order by s.id,s.version desc;

-- name: RecordVersions :many
select n.id::text as id, n.kind, n.version, m.display_name as name, n.added as at, n.content
from discovery_notes n join members m on m.id=n.author_id where n.discovery_id=sqlc.arg(discovery_id)::uuid and n.id=sqlc.arg(id)::uuid order by n.version desc limit 50;

-- name: LatestRecords :many
select distinct on(n.id) n.id::text as id, n.kind, n.version, m.display_name as name, n.added as at, n.content
from discovery_notes n join members m on m.id=n.author_id where n.discovery_id=sqlc.arg(discovery_id)::uuid order by n.id,n.version desc;

-- name: CandidateRecord :one
select n.id::text as id, n.kind, n.version, m.display_name as name, n.added as at, n.content
from discovery_notes n join members m on m.id=n.author_id where n.discovery_id=sqlc.arg(discovery_id)::uuid and n.kind='candidate' and n.id=sqlc.arg(id)::uuid and (sqlc.arg(version)::int=0 or n.version=sqlc.arg(version)::int) order by n.version desc limit 1;

-- name: SourceIsCurrent :one
select (max(version)=sqlc.arg(version)::int and bool_and(private=sqlc.arg(private)::boolean and (author_id=app_member() or sqlc.arg(admin)::boolean or (not private and kind in ('interview','minutes')))))::boolean as current
from discovery_sources where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid having count(*)>0;

-- name: DuplicateSource :one
select id::text from discovery_sources where discovery_id=sqlc.arg(discovery_id)::uuid and digest=sqlc.arg(digest) and private=sqlc.arg(private)::boolean limit 1;

-- name: InsertSource :exec
insert into discovery_sources(discovery_id,id,version,author_id,title,kind,body,digest,private) values(sqlc.arg(discovery_id)::uuid,sqlc.arg(id)::uuid,sqlc.arg(version)::int,coalesce((select author_id from discovery_sources where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid limit 1),app_member()),sqlc.arg(title),sqlc.arg(kind),sqlc.arg(body),sqlc.arg(digest),sqlc.arg(private)::boolean);

-- name: LatestNoteState :one
select version,coalesce((content->>'confirmed')::boolean,false)::boolean as confirmed from discovery_notes where discovery_id=sqlc.arg(discovery_id)::uuid and id=sqlc.arg(id)::uuid and kind=sqlc.arg(kind) order by version desc limit 1;

-- name: PublicSourceExists :one
select exists(select from discovery_sources where discovery_id=sqlc.arg(discovery_id)::uuid and not private and id::text||':'||version::text=sqlc.arg(ref)::text);

-- name: InsertNote :exec
insert into discovery_notes(discovery_id,id,version,author_id,kind,content)values(sqlc.arg(discovery_id)::uuid,sqlc.arg(id)::uuid,sqlc.arg(version)::int,app_member(),sqlc.arg(kind),sqlc.arg(content)::jsonb);

-- name: ApplicationCapabilityRef :one
select c.id::text from elements c join ext_capability x on x.element_id=c.id join relations r on r.target_id=c.id and r.tenant_id=c.tenant_id join relation_types rt on rt.id=r.type_id and rt.tenant_id=c.tenant_id where r.source_id=sqlc.arg(application)::uuid and c.title=sqlc.arg(capability) and rt.ea_category='capability' and not rt.archived and c.deleted_at is null and not c.is_draft order by c.id limit 1;

-- name: OwnNote :one
select s.id::text as id, s.version, s.body from (select distinct on(id) id, version, title, kind, body, private, author_id from discovery_sources
 where discovery_id=sqlc.arg(discovery_id)::uuid order by id, version desc) s
where s.title=sqlc.arg(title) and s.kind='note' and not s.private and s.author_id=app_member() order by s.version desc limit 1;
