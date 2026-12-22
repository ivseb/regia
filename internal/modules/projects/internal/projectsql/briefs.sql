-- name: MatchBriefs :many
select project_id::text,digest,extract_digest,signature from project_briefs
where digest=$1 or extract_digest=$2 or signature && @signature::bigint[];

-- name: ProjectsOfOrigin :many
select project_id::text from project_briefs where upper(content->>'origin')=upper(@origin::text)
union select pr.project_id::text from project_requests pr join elements e on e.id=pr.request_id and e.tenant_id=pr.tenant_id where e.ref=upper(@origin::text) and e.deleted_at is null;

-- name: LiveTitles :many
select e.id::text,e.title from ext_project p
join elements e on e.id=p.element_id and e.tenant_id=p.tenant_id
where e.deleted_at is null and not e.is_draft;

-- name: LatestBrief :one
select revision,content from project_briefs where project_id=$1 order by revision desc limit 1;

-- name: LockBrief :exec
select pg_advisory_xact_lock(hashtextextended('project-brief:'||app_tenant()::text,0));

-- name: SaveBrief :exec
insert into project_briefs(tenant_id,project_id,revision,digest,extract_digest,signature,content,created_by)
values(app_tenant(),$1,$2,$3,$4,$5,$6,$7);

-- name: HasRequirement :one
select exists(select 1 from ext_requirement x join elements e on e.id=x.element_id and e.tenant_id=x.tenant_id where x.project_id=$1 and e.deleted_at is null and lower(trim(e.body_text))=lower(trim(@body::text)));

-- name: HasWorkPackage :one
select exists(select 1 from ext_work_package w join elements e on e.id=w.element_id and e.tenant_id=w.tenant_id where w.project_id=$1 and w.application_id=$2 and e.deleted_at is null);

-- name: BriefHistory :many
select b.revision,b.created_at,coalesce(m.display_name,'')::text author,b.content
from project_briefs b left join members m on m.tenant_id=b.tenant_id and m.id=b.created_by
where project_id=$1 order by revision desc limit 25;
