-- name: LatestPublications :many
select distinct on(candidate_id) candidate_id::text as id, version, request_id::text as request, fingerprint, fields
from discovery_publications where discovery_id=sqlc.arg(discovery_id)::uuid order by candidate_id,version desc;

-- name: RequestDecisions :many
select coalesce(g.version,0)::int as version, a.status as decision, coalesce(g.unchanged,false)::boolean as matches,
 exists(select from approval_conditions c where c.request_id=a.id and c.tenant_id=a.tenant_id and c.status='open') as open
from approval_requests a left join discovery_gates g on g.tenant_id=a.tenant_id and g.approval_id=a.id
where a.element_id=sqlc.arg(request)::uuid and a.subject='stage_gate' order by a.requested_at desc,a.id desc limit 25;

-- name: ProjectIDOfRequest :one
select project_id::text from project_requests where request_id=sqlc.arg(request)::uuid and carries_request_scope;

-- name: TransferExists :one
select exists(select from discovery_transfers where request_id=sqlc.arg(request)::uuid and project_id=sqlc.arg(project)::uuid);

-- name: LastPublication :one
select version, request_id::text as request, fingerprint, fields from discovery_publications
where discovery_id=sqlc.arg(discovery_id)::uuid and candidate_id=sqlc.arg(candidate_id)::uuid order by version desc limit 1;

-- name: LockElement :exec
select id from elements where id=sqlc.arg(id)::uuid for update;

-- name: LockElements :exec
select id from elements where id in(sqlc.arg(first)::uuid,sqlc.arg(second)::uuid) order by id for update;

-- name: RequestBlocked :one
select (exists(select from project_requests where request_id=sqlc.arg(request)::uuid) or coalesce((select status not in('deferred','cancelled') from approval_requests where element_id=sqlc.arg(request)::uuid and subject='stage_gate' order by requested_at desc,id desc limit 1),false))::boolean;

-- name: InsertPublication :exec
insert into discovery_publications(discovery_id,candidate_id,version,request_id,request_version,fingerprint,fields) values(sqlc.arg(discovery_id)::uuid,sqlc.arg(candidate_id)::uuid,sqlc.arg(version)::int,sqlc.arg(request_id)::uuid,sqlc.arg(request_version)::int,sqlc.arg(fingerprint),sqlc.arg(fields)::text[]);

-- name: LockProjectBriefs :exec
select pg_advisory_xact_lock(hashtextextended('project-brief:'||app_tenant()::text,0));

-- name: BriefOwner :one
select project_id::text from project_briefs where digest=sqlc.arg(digest) or extract_digest=sqlc.arg(extract) order by revision desc limit 1;

-- name: InsertBrief :exec
insert into project_briefs(tenant_id,project_id,revision,digest,extract_digest,signature,content,created_by) values(app_tenant(),sqlc.arg(project)::uuid,sqlc.arg(revision)::int,sqlc.arg(digest),sqlc.arg(extract),sqlc.arg(signature)::bigint[],sqlc.arg(content),app_member());

-- name: InsertTransfer :exec
insert into discovery_transfers(request_id,project_id,version,mapping) values(sqlc.arg(request)::uuid,sqlc.arg(project)::uuid,sqlc.arg(version)::int,sqlc.arg(mapping));
