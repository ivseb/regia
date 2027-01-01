-- name: LinkedProjects :many
select project_id from project_requests where request_id = $1 order by created_at;

-- name: LinkedRequests :many
select request_id from project_requests where project_id = $1 order by created_at;

-- name: ExistingProjects :many
select pr.project_id from project_requests pr
join elements e on e.tenant_id = pr.tenant_id and e.id = pr.project_id and e.deleted_at is null
where pr.request_id = $1;

-- name: HasActiveProject :one
select exists (select 1 from project_requests pr
join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
left join options o on o.tenant_id = p.tenant_id and o.id = p.state_id
where pr.request_id = $1 and coalesce(o.category, '') <> 'cancelled');

-- name: HasRequest :one
select exists (select 1 from project_requests where project_id = $1);

-- name: SponsorAndUnit :one
select
(select sh.member_id from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
   where sh.element_id = $1 and r.key = 'sponsor' and sh.member_id is not null order by sh.created_at limit 1) as sponsor_id,
(select sh.holder_unit_id from role_assignments sh where sh.element_id = $1 and sh.holder_unit_id is not null order by sh.created_at limit 1) as unit_id;

-- name: LinkRequest :exec
insert into project_requests (tenant_id, project_id, request_id) values (app_tenant(), $1, $2) on conflict do nothing;
