-- Chiave di oggi o di prima della rinumerazione (alias): i commit vecchi restano collegati.
-- name: CommitElementByKey :one
select e.id, e.space_id from elements e
where e.id = (select element_ref_id(sqlc.arg(ref)::text)) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id));

-- name: ElementCommitAdd :execrows
insert into element_commits (tenant_id, id, element_id, service_id, repository, sha, title, author, committed_at, url, source, pr_number)
values (app_tenant(), sqlc.arg(id), sqlc.arg(element_id), sqlc.arg(service_id), sqlc.arg(repository), sqlc.arg(sha), sqlc.arg(title), sqlc.arg(author), sqlc.arg(committed_at), sqlc.arg(url), sqlc.arg(source), sqlc.narg(pr_number))
on conflict (tenant_id, element_id, sha) do nothing;

-- name: DoraPointsExist :one
select exists (select 1 from metric_points where metric_key like 'dora.%');

-- name: ElementCommitsList :many
select c.sha, c.title, c.author, c.committed_at, c.repository, c.url, c.source, c.pr_number, sv.name
from element_commits c join services sv on sv.tenant_id = c.tenant_id and sv.id = c.service_id
where c.element_id = sqlc.arg(element_id) order by c.committed_at desc, c.sha limit 200;

-- name: ServiceCommitAdd :execrows
insert into service_commits (tenant_id, id, service_id, sha, title, author, committed_at, url)
values (app_tenant(), sqlc.arg(id), sqlc.arg(service_id), sqlc.arg(sha), sqlc.arg(title), sqlc.arg(author), sqlc.arg(committed_at), sqlc.arg(url))
on conflict (tenant_id, service_id, sha) do nothing;
