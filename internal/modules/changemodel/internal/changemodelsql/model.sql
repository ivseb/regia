-- name: ModelState :one
select coalesce(e.ref, '')::text as key, coalesce(o.name, '')::text as state, coalesce(o.category, '')::text as category from elements e
left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id where e.id::text = sqlc.arg(id)::text;

-- name: ModelCategory :one
select coalesce(o.category, '')::text as category, coalesce(e.ref, '')::text as key from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id::text = sqlc.arg(id)::text;

-- name: ElementCategory :one
select coalesce(o.category, '')::text from elements e left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.id::text = sqlc.arg(id)::text;

-- name: StandardAuthorization :one
select authorization_ref from changes where element_id::text = sqlc.arg(element_id)::text and authorized_via = 'standard';

-- name: ElementKeys :one
select coalesce((select ref from elements where id::text = sqlc.arg(incident_id)::text), '')::text as incident_key,
    coalesce((select ref from elements where id::text = sqlc.arg(change_id)::text), '')::text as change_key;

-- name: ModelUsage :one
select count(*) from changes where authorized_via = 'standard' and upper(authorization_ref) = upper($1);

-- name: ModelElementIDs :many
select e.id::text from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where t.key = $1 and e.deleted_at is null and not e.is_draft order by e.number desc;

-- name: ExpiredModelIDs :many
select e.id::text from ext_change_model x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and o.category = 'done' and x.valid_until < sqlc.arg(today)::date;

-- name: ResolveModel :one
select e.id::text from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
where t.key = sqlc.arg(type_key) and e.deleted_at is null and (upper(e.ref) = upper(sqlc.arg(ref)::text) or e.id::text = sqlc.arg(ref)::text
   or exists (select 1 from element_key_aliases a where a.element_id = e.id and upper(a.alias) = upper(sqlc.arg(ref)::text)))
limit 1;

-- name: RevocationElementIDs :many
select e.id::text from ext_change_model x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
where e.deleted_at is null and o.category = 'done' and x.revoke_proposed_at is not null order by x.revoke_proposed_at;

-- name: StandardChangePoints :many
select ch.element_id::text from changes ch
where ch.element_id is not null and ch.authorized_via = 'standard'
  and exists (select 1 from deployments_live d join environments en on en.tenant_id = d.tenant_id and en.id = d.environment_id
              where d.change_id = ch.id and en.is_production and d.status = 'succeeded' and (d.started_at > sqlc.narg(since) or sqlc.narg(since) is null))
order by md5(ch.element_id::text || sqlc.arg(meeting_id)::text);

-- name: EmergencyChangePoints :many
select ch.element_id::text from changes ch
where ch.element_id is not null and ch.authorized_via = 'restricted_cab'
  and not exists (select 1 from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
                  where i.element_id = ch.element_id and i.purpose = 'retrospective_review' and i.outcome in ('approved', 'rejected') and m.status <> 'cancelled')
order by ch.authorized_at;
