-- name: RenovatePolicy :one
select policy from renovate_policy;

-- name: SaveRenovatePolicy :exec
insert into renovate_policy (tenant_id, policy, updated_by, updated_at) values (app_tenant(), sqlc.arg(policy), sqlc.narg(updated_by), sqlc.arg(at))
on conflict (tenant_id) do update set policy = excluded.policy, updated_by = excluded.updated_by, updated_at = excluded.updated_at;

-- name: ResolveService :one
select sv.id, sv.name, sv.repository, sv.provider, sv.application_element_id, ae.ref as application_ref, ae.title as application_title, a.criticality
from services sv
left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
left join ext_application a on a.tenant_id = sv.tenant_id and a.element_id = sv.application_element_id
where sv.archived_at is null and (sv.id::text = sqlc.arg(ref)::text or lower(sv.name) = lower(sqlc.arg(ref)::text) or lower(coalesce(sv.repository, '')) = lower(sqlc.arg(ref)::text))
order by (sv.id::text = sqlc.arg(ref)::text) desc, (lower(sv.name) = lower(sqlc.arg(ref)::text)) desc limit 1;

-- name: ServiceFixLocks :many
select distinct c.package, sv.name as service, ('FX-' || fa.number)::text as fix, fa.status, fa.url
from fix_attempts fa join services sv on sv.tenant_id = fa.tenant_id and sv.id = fa.service_id
join fix_attempt_changes c on c.tenant_id = fa.tenant_id and c.attempt_id = fa.id and c.strategy <> 'undeclared' and c.layer = 'app'
where fa.status in ('proposed','ready','merged') and fa.service_id = any(sqlc.arg(service_ids)::uuid[])
order by 1, 3;

-- name: OpenDependencyUpdates :many
select u.id, u.service_id, sv.name as service, ae.ref as application_ref, ae.title as application_title, u.ref, u.engine, u.title, u.url, u.update_type, u.state,
	u.packages, u.override, u.automerge, u.opened_at, u.seen_at, u.impact
from dependency_updates u join services sv on sv.tenant_id = u.tenant_id and sv.id = u.service_id
left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id and ae.deleted_at is null
where sv.archived_at is null and u.closed_at is null and u.service_id = any(sqlc.arg(service_ids)::uuid[]) order by u.opened_at, u.ref, u.id;

-- name: RepoConfigOfService :one
select path, content, source, read_at, found from renovate_repo_configs where service_id = sqlc.arg(service_id);

-- name: HasEngineUpdates :one
select exists (select 1 from dependency_updates where service_id = sqlc.arg(service_id) and engine = sqlc.arg(engine)::text);

-- name: RenovateProposals :many
select p.repository, p.path, p.branch, p.pr_number, p.pr_url, m.display_name as created_by_name, p.created_at, p.closed_at from renovate_proposals p
left join members m on m.tenant_id = p.tenant_id and m.id = p.created_by where p.service_id = sqlc.arg(service_id) order by p.created_at desc limit 10;

-- name: PullRequestConnector :one
select r.full_name, i.kind from connector_repositories r
join integrations i on i.tenant_id = r.tenant_id and i.id = r.integration_id and i.active and i.kind in ('github', 'gitea')
where lower(r.full_name) = lower(sqlc.arg(repository)::text) and r.missing_since is null and not r.archived
order by (i.kind = sqlc.arg(provider)::text) desc, (i.kind = 'github') desc limit 1;

-- name: UpsertRepoConfig :exec
insert into renovate_repo_configs (tenant_id, service_id, path, content, source, read_at, found)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(path), sqlc.arg(content), sqlc.arg(source), sqlc.arg(read_at), sqlc.arg(found))
on conflict (tenant_id, service_id) do update set path = excluded.path, content = excluded.content, source = excluded.source, read_at = excluded.read_at,
  found = excluded.found;

-- name: InsertRenovateProposal :exec
insert into renovate_proposals (tenant_id, service_id, repository, path, branch, pr_number, pr_url, created_by, created_at)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(repository), sqlc.arg(path), sqlc.arg(branch), sqlc.narg(pr_number), sqlc.narg(pr_url), sqlc.narg(created_by), sqlc.arg(created_at));

-- name: UpsertDependencyUpdate :exec
insert into dependency_updates (tenant_id, service_id, ref, engine, title, url, update_type, state, packages, override, automerge, opened_at, seen_at, impact)
values (app_tenant(), sqlc.arg(service_id), sqlc.arg(ref), sqlc.arg(engine), sqlc.arg(title), sqlc.narg(url), sqlc.arg(update_type), sqlc.arg(state), sqlc.arg(packages),
	sqlc.arg(override), sqlc.arg(automerge), sqlc.arg(opened_at), sqlc.arg(seen_at), sqlc.narg(impact))
on conflict (tenant_id, service_id, ref) do update set engine = excluded.engine, title = excluded.title, url = excluded.url,
  update_type = excluded.update_type, state = excluded.state, packages = excluded.packages, override = excluded.override, automerge = excluded.automerge,
  opened_at = least(dependency_updates.opened_at, excluded.opened_at), seen_at = excluded.seen_at, impact = excluded.impact, closed_at = null;

-- name: CloseMissingUpdates :exec
update dependency_updates set closed_at = sqlc.arg(at) where service_id = sqlc.arg(service_id) and closed_at is null and not (ref = any(sqlc.arg(refs)::text[]))
	and (not sqlc.arg(same_engine)::bool or engine = sqlc.arg(engine)::text);

-- name: ServicesWithOpenUpdates :many
select sv.id from services sv left join elements ae on ae.tenant_id = sv.tenant_id and ae.id = sv.application_element_id
where sv.archived_at is null and (sqlc.arg(application)::text = '' or sv.application_element_id::text = sqlc.arg(application)::text
	or ae.id = (select element_ref_id(sqlc.arg(application)::text)) or lower(coalesce(ae.ref, '')) = lower(sqlc.arg(application)::text))
  and (sqlc.arg(service)::text = '' or sv.id::text = sqlc.arg(service)::text or lower(sv.name) = lower(sqlc.arg(service)::text))
  and exists (select 1 from dependency_updates u where u.tenant_id = sv.tenant_id and u.service_id = sv.id and u.closed_at is null);

-- name: ServiceIDByName :one
select id from services where lower(name) = lower(sqlc.arg(name)::text);

-- name: CloseVanishedProposals :exec
update renovate_proposals set closed_at = sqlc.arg(at) where service_id = sqlc.arg(service_id) and closed_at is null and pr_number is not null
	and not (pr_number = any(sqlc.arg(open_numbers)::int[])) and created_at < sqlc.arg(before);

-- name: HasOpenEngineUpdates :one
select exists (select 1 from dependency_updates u join services sv on sv.tenant_id = u.tenant_id and sv.id = u.service_id
	where lower(sv.name) = lower(sqlc.arg(name)::text) and u.engine = sqlc.arg(engine)::text and u.closed_at is null);
