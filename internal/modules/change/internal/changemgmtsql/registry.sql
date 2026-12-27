-- name: ChangeKindElement :one
select kind, element_id from changes where id = $1;

-- name: ReleaseNoted :one
select exists (select 1 from activities where element_id = sqlc.arg(element_id)::uuid and kind = 'release');

-- name: ChangeNumber :one
select number from changes where id = $1;

-- name: ChangeToGive :one
select c.number, c.title, (c.element_id is not null)::boolean as has_element,
    (exists (select 1 from deployments_live d join environments e on e.tenant_id = d.tenant_id and e.id = d.environment_id
             where d.change_id = c.id and e.is_production and d.status = 'succeeded')
     or exists (select 1 from releases r join environments e on e.tenant_id = r.tenant_id and e.id = r.environment_id
             where r.change_id = c.id and e.is_production and r.withdrawn_at is null))::boolean as in_production
from changes c where c.id = $1 and c.kind = 'change' for update of c;

-- name: SetChangeElement :exec
update changes set element_id = $2, updated_at = now() where id = $1;

-- name: ChangeApplications :many
select distinct application_element_id::text as application_element_id from (
    select d.application_element_id from deployments d where d.change_id = sqlc.arg(change_id)
    union all
    select sv.application_element_id from releases r join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id where r.change_id = sqlc.arg(change_id)) x
where application_element_id is not null;

-- name: RelateApplications :exec
insert into relations (tenant_id, id, type_id, source_id, target_id)
select app_tenant(), gen_random_uuid(), rt.id, sqlc.arg(element_id)::uuid, a.id from relation_types rt, elements a
where rt.key = sqlc.arg(relation_key) and a.id::text = any(sqlc.arg(apps)::text[]) and a.deleted_at is null
  and not exists (select 1 from relations x where x.type_id = rt.id and x.source_id = sqlc.arg(element_id)::uuid and x.target_id = a.id);

-- name: CopyApplicationOwners :exec
insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id, holder_unit_id)
select app_tenant(), sqlc.arg(element_id)::uuid, sh.role_id, sh.member_id, sh.group_id, sh.holder_unit_id from role_assignments sh
join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = sqlc.arg(role_key)
where sh.element_id::text = any(sqlc.arg(apps)::text[]) on conflict do nothing;

-- name: TakeApplicationsUnit :exec
-- Un change senza unità prende quella delle applicazioni toccate, se è una sola ed è attiva.
update elements e set unit_id = a.unit_id
from (select min(x.unit_id::text)::uuid as unit_id from elements x join org_units u on u.id = x.unit_id and not u.archived
      where x.id::text = any(sqlc.arg(apps)::text[]) having count(distinct x.unit_id) = 1) a
where e.id = sqlc.arg(element_id)::uuid and e.unit_id is null;

-- name: FirstRelease :one
select sv.name, r.version, coalesce(en.name, '')::text as environment from releases r
join services sv on sv.tenant_id = r.tenant_id and sv.id = r.service_id
left join environments en on en.tenant_id = r.tenant_id and en.id = r.environment_id
where r.change_id = $1 order by r.released_at limit 1;

-- name: ChangeRowByElement :one
select id::text from changes where element_id = $1;

-- name: ChangeByNumber :one
select id::text as id, element_id from changes where number = sqlc.arg(number)::text or sqlc.arg(number)::text = any(aliases) order by number = sqlc.arg(number)::text desc limit 1;

-- name: AdoptChangeRow :exec
update changes set element_id = sqlc.arg(element_id), updated_at = now(),
    aliases = case when sqlc.arg(alias)::text <> '' and not (sqlc.arg(alias)::text = any(aliases)) and not exists (select 1 from changes o where o.id <> changes.id and (sqlc.arg(alias)::text = o.number or sqlc.arg(alias)::text = any(o.aliases)))
                   then aliases || sqlc.arg(alias)::text else aliases end
where id = sqlc.arg(id);

-- name: NumberUsed :one
select exists (select 1 from changes where number = sqlc.arg(number)::text or sqlc.arg(number)::text = any(aliases));

-- name: InsertChange :exec
insert into changes (tenant_id, id, number, aliases, title, element_id) values (app_tenant(), $1, $2, $3, $4, $5);

-- name: ChangeElementIfChange :one
select element_id from changes where id = $1 and kind = 'change';

-- name: ChangeScopeReview :one
select (scope_review <> '')::boolean from changes where id = $1;

-- name: ScopeReviewElementIDs :many
select element_id::text from changes where element_id = any(sqlc.arg(element_ids)::uuid[]) and scope_review <> '';
